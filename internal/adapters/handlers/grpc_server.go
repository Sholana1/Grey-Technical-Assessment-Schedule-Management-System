package handlers

import (
	"context"
	"errors"
	"time"

	appointmentpb "appointment-service/api/proto"
	"appointment-service/internal/core/domain"
	"appointment-service/internal/core/ports"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type GRPCServer struct {
	appointmentpb.UnimplementedAppointmentServiceServer
	service ports.AppointmentService
}

func NewGRPCServer(service ports.AppointmentService) *GRPCServer {
	return &GRPCServer{
		service: service,
	}
}

func (s *GRPCServer) CreateAppointment(ctx context.Context, req *appointmentpb.CreateAppointmentRequest) (*appointmentpb.CreateAppointmentResponse, error) {

	appointment := &domain.Appointment{
		UserID:      parseUUID(req.UserId),
		Title:       req.Title,
		Description: req.Description,
		StartTime:   req.StartTime.AsTime(),
		EndTime:     req.EndTime.AsTime(),
		Location:    req.Location,
		Priority:    int(req.Priority),
		IsRecurring: req.IsRecurring,
	}

	if req.RecurrenceRule != "" {
		rule := req.RecurrenceRule
		appointment.RecurrenceRule = &rule
	}

	result, err := s.service.CreateAppointment(ctx, appointment, false)
	if err != nil {
		if errors.Is(err, domain.ErrSchedulingConflict) {
			return &appointmentpb.CreateAppointmentResponse{
				Appointment:      domainToProto(appointment),
				ConflictDetected: true,
				ConflictMessage:  buildConflictMessage(result),
			}, nil
		}
		return nil, status.Errorf(codes.Internal, "failed to create appointment: %v", err)
	}

	return &appointmentpb.CreateAppointmentResponse{
		Appointment:      domainToProto(appointment),
		ConflictDetected: result.HasConflict,
		ConflictMessage:  buildConflictMessage(result),
	}, nil
}

func (s *GRPCServer) GetAppointment(ctx context.Context, req *appointmentpb.GetAppointmentRequest) (*appointmentpb.GetAppointmentResponse, error) {
	id := parseUUID(req.Id)

	appointment, err := s.service.GetAppointment(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrAppointmentNotFound) {
			return nil, status.Errorf(codes.NotFound, "appointment not found")
		}
		return nil, status.Errorf(codes.Internal, "failed to get appointment: %v", err)
	}

	return &appointmentpb.GetAppointmentResponse{
		Appointment: domainToProto(appointment),
	}, nil
}

func (s *GRPCServer) ListAppointments(ctx context.Context, req *appointmentpb.ListAppointmentsRequest) (*appointmentpb.ListAppointmentsResponse, error) {
	userID := parseUUID(req.UserId)

	var startFrom, endUntil *time.Time
	if req.StartFrom != nil {
		t := req.StartFrom.AsTime()
		startFrom = &t
	}
	if req.EndUntil != nil {
		t := req.EndUntil.AsTime()
		endUntil = &t
	}

	appointments, err := s.service.ListAppointments(ctx, userID, startFrom, endUntil)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list appointments: %v", err)
	}

	protoAppointments := make([]*appointmentpb.Appointment, len(appointments))
	for i, appt := range appointments {
		protoAppointments[i] = domainToProto(appt)
	}

	return &appointmentpb.ListAppointmentsResponse{
		Appointments: protoAppointments,
	}, nil
}

func (s *GRPCServer) DeleteAppointment(ctx context.Context, req *appointmentpb.DeleteAppointmentRequest) (*appointmentpb.DeleteAppointmentResponse, error) {
	id := parseUUID(req.Id)

	err := s.service.DeleteAppointment(ctx, id, req.DeleteSeries)
	if err != nil {
		if errors.Is(err, domain.ErrAppointmentNotFound) {
			return nil, status.Errorf(codes.NotFound, "appointment not found")
		}
		return nil, status.Errorf(codes.Internal, "failed to delete appointment: %v", err)
	}

	return &appointmentpb.DeleteAppointmentResponse{
		Success: true,
	}, nil
}

func (s *GRPCServer) CheckAvailability(ctx context.Context, req *appointmentpb.CheckAvailabilityRequest) (*appointmentpb.CheckAvailabilityResponse, error) {
	userID := parseUUID(req.UserId)
	start := req.StartTime.AsTime()
	end := req.EndTime.AsTime()

	var excludeID *uuid.UUID
	if req.ExcludeAppointmentId != "" {
		id := parseUUID(req.ExcludeAppointmentId)
		excludeID = &id
	}

	result, err := s.service.CheckAvailability(ctx, userID, start, end, excludeID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to check availability: %v", err)
	}

	conflicts := make([]*appointmentpb.Appointment, len(result.Conflicts))
	for i, conflict := range result.Conflicts {
		conflicts[i] = domainToProto(conflict)
	}

	return &appointmentpb.CheckAvailabilityResponse{
		Available:               !result.HasConflict,
		ConflictingAppointments: conflicts,
	}, nil
}

func parseUUID(s string) uuid.UUID {
	id, _ := uuid.Parse(s)
	return id
}

func domainToProto(a *domain.Appointment) *appointmentpb.Appointment {
	if a == nil {
		return nil
	}

	proto := &appointmentpb.Appointment{
		Id:          a.ID.String(),
		UserId:      a.UserID.String(),
		Title:       a.Title,
		Description: a.Description,
		StartTime:   timestamppb.New(a.StartTime),
		EndTime:     timestamppb.New(a.EndTime),
		Location:    a.Location,
		Priority:    int32(a.Priority),
		IsRecurring: a.IsRecurring,
		CreatedAt:   timestamppb.New(a.CreatedAt),
		UpdatedAt:   timestamppb.New(a.UpdatedAt),
	}

	if a.RecurrenceRule != nil {
		proto.RecurrenceRule = *a.RecurrenceRule
	}

	return proto
}

func buildConflictMessage(result *domain.ConflictResult) string {
	if !result.HasConflict {
		return ""
	}

	msg := "Scheduling conflict detected with: "
	for i, conflict := range result.Conflicts {
		if i > 0 {
			msg += ", "
		}
		msg += conflict.Title
	}

	if result.CanOverride {
		msg += ". You can override these appointments with higher priority."
	}

	return msg
}
