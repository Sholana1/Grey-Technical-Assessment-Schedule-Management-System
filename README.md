# Appointment Scheduling Service

A production-ready gRPC-based appointment scheduling backend built with Go, featuring distributed locking, event streaming, and comprehensive observability.

## Architecture Overview

```
┌─────────────────┐      ┌──────────────────┐      ┌─────────────────┐
│   gRPC Client   │──────▶│  Appointment     │──────▶│   PostgreSQL    │
│   (React/TS)    │      │  Service (Go)    │      │   (Primary DB)  │
└─────────────────┘      └──────────────────┘      └─────────────────┘
                                │
           ┌────────────────────┼────────────────────┐
           ▼                    ▼                    ▼
    ┌─────────────┐     ┌─────────────┐     ┌─────────────┐
    │    Redis    │     │    Kafka    │     │   Jaeger    │
    │    (Lock)   │     │   (Events)  │     │   (Traces)  │
    └─────────────┘     └─────────────┘     └─────────────┘
```

## Features

- **Appointment CRUD**: Create, read, update, delete appointments
- **Conflict Detection**: Automatic detection of scheduling conflicts with priority-based override
- **Distributed Locking**: Redis-based locks prevent race conditions in concurrent bookings
- **Event Streaming**: Kafka integration for real-time event publishing
- **Observability**: OpenTelemetry tracing with Jaeger
- **Recurring Appointments**: Support for recurring appointment patterns (RRULE format)

## Tech Stack

- **Language**: Go 1.21+
- **Communication**: gRPC with Protocol Buffers
- **Database**: PostgreSQL 15
- **Cache/Lock**: Redis 7
- **Message Bus**: Kafka (Confluent Platform)
- **Tracing**: OpenTelemetry + Jaeger
- **Deployment**: Docker & Docker Compose

## Project Structure

```
appointment-service/
├── api/proto/              # Protocol Buffer definitions
├── internal/
│   ├── core/
│   │   ├── domain/         # Business entities & logic
│   │   ├── ports/          # Interface definitions (Repository, Service, etc.)
│   │   └── services/       # Business logic implementation
│   └── adapters/
│       ├── handlers/       # gRPC server handlers
│       ├── repositories/   # PostgreSQL implementations
│       ├── cache/          # Redis distributed locks
│       └── messaging/      # Kafka event publisher
├── cmd/server/             # Application entrypoint
├── docker-compose.yml      # Infrastructure orchestration
└── Dockerfile              # Service containerization
```

## Quick Start

### Prerequisites

- Docker 20.10+
- Docker Compose 2.0+
- Go 1.21+ (for local development)
- protoc (for regenerating protobuf code)

### Running with Docker Compose

1. **Clone and start all services:**

```bash
cd appointment-service
docker-compose up -d
```

This starts:
- PostgreSQL on port 5432
- Redis on port 6379
- Kafka on port 9092
- Jaeger UI on port 16686
- Appointment Service on port 50051

2. **Verify services are healthy:**

```bash
docker-compose ps
```

3. **View logs:**

```bash
docker-compose logs -f appointment-service
```

4. **Access Jaeger UI:**

Open http://localhost:16686 to view distributed traces.

### Local Development

1. **Install dependencies:**

```bash
go mod download
```

2. **Generate protobuf code:**

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

protoc --go_out=. --go_opt=paths=source_relative \
       --go-grpc_out=. --go-grpc_opt=paths=source_relative \
       api/proto/appointment.proto
```

3. **Start infrastructure:**

```bash
docker-compose up -d postgres redis kafka jaeger
```

4. **Run the service:**

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/appointments?sslmode=disable"
export REDIS_ADDR="localhost:6379"
export KAFKA_ENABLED="true"
export KAFKA_BROKERS="localhost:9092"
export JAEGER_ENDPOINT="http://localhost:14268/api/traces"

go run cmd/server/main.go
```

## gRPC API

### Service Definition

```protobuf
service AppointmentService {
  rpc CreateAppointment(CreateAppointmentRequest) returns (CreateAppointmentResponse);
  rpc GetAppointment(GetAppointmentRequest) returns (GetAppointmentResponse);
  rpc ListAppointments(ListAppointmentsRequest) returns (ListAppointmentsResponse);
  rpc DeleteAppointment(DeleteAppointmentRequest) returns (DeleteAppointmentResponse);
  rpc CheckAvailability(CheckAvailabilityRequest) returns (CheckAvailabilityResponse);
}
```

### Example Requests

Using `grpcurl`:

```bash
# Create an appointment
grpcurl -plaintext -d '{
  "user_id": "550e8400-e29b-41d4-a716-446655440000",
  "title": "Team Meeting",
  "description": "Weekly sync",
  "start_time": "2026-03-20T10:00:00Z",
  "end_time": "2026-03-20T11:00:00Z",
  "location": "Conference Room A",
  "priority": 8
}' localhost:5000 appointment.AppointmentService/CreateAppointment

# List appointments
grpcurl -plaintext -d '{
  "user_id": "550e8400-e29b-41d4-a716-446655440000"
}' localhost:5000 appointment.AppointmentService/ListAppointments

# Check availability
grpcurl -plaintext -d '{
  "user_id": "550e8400-e29b-41d4-a716-446655440000",
  "start_time": "2026-03-20T10:00:00Z",
  "end_time": "2026-03-20T11:00:00Z"
}' localhost:5000 appointment.AppointmentService/CheckAvailability
```

## Configuration

| Environment Variable | Default | Description |
|---------------------|---------|-------------|
| `PORT` | 5000 | gRPC server port |
| `DATABASE_URL` | postgres://postgres:postgres@localhost:5432/appointments?sslmode=disable | PostgreSQL connection string |
| `REDIS_ADDR` | localhost:6379 | Redis server address |
| `REDIS_PASSWORD` | (empty) | Redis password |
| `REDIS_DB` | 0 | Redis database number |
| `KAFKA_ENABLED` | false | Enable Kafka event publishing |
| `KAFKA_BROKERS` | localhost:9092 | Kafka broker addresses |
| `KAFKA_TOPIC` | appointment-events | Kafka topic for events |
| `JAEGER_ENDPOINT` | http://localhost:14268/api/traces | Jaeger collector endpoint |
| `SAMPLE_RATE` | 1.0 | OpenTelemetry sampling rate (0.0-1.0) |
| `ENVIRONMENT` | development | Environment tag for traces |

## Conflict Resolution

The service implements priority-based conflict resolution:

1. **Conflict Detection**: Two appointments conflict if their time ranges overlap for the same user
2. **Priority Override**: Higher priority appointments (1-10 scale) can override lower priority ones
3. **Explicit Override**: Clients must explicitly set `allow_override=true` to enable automatic deletion of conflicting appointments

Example flow:
```
1. User A books "Important Meeting" priority 9 at 10:00-11:00
2. User A tries to book "Casual Chat" priority 5 at 10:30-11:30
3. System detects conflict and rejects (or overrides if allowed)
```

## Concurrent Access Handling

The service uses Redis distributed locks to handle concurrent booking attempts:

- **Lock Scope**: Per-user schedule locks (`lock:user:{userID}:schedule`)
- **Lock TTL**: 10 seconds (configurable)
- **Lock Token**: Random 32-byte token ensures only the lock holder can release
- **Retry**: Failed lock acquisition returns error immediately (fail-fast)

This ensures that even with multiple service instances, no two bookings can simultaneously modify the same user's schedule.

## Event Streaming

When Kafka is enabled, the following events are published:

| Event Type | Description |
|------------|-------------|
| `APPOINTMENT_CREATED` | New appointment created |
| `APPOINTMENT_UPDATED` | Appointment modified |
| `APPOINTMENT_DELETED` | Appointment removed |
| `CONFLICT_DETECTED` | Scheduling conflict found |
| `OVERRIDE_OCCURRED` | Priority override executed |

Event schema:
```json
{
  "type": "APPOINTMENT_CREATED",
  "appointment": { /* appointment object */ },
  "timestamp": "2026-03-17T10:00:00Z",
  "metadata": { "key": "value" }
}
```

## Database Schema

```sql
CREATE TABLE appointments (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL,
    title VARCHAR(255) NOT NULL,
    description TEXT,
    start_time TIMESTAMP WITH TIME ZONE NOT NULL,
    end_time TIMESTAMP WITH TIME ZONE NOT NULL,
    location VARCHAR(255),
    priority INTEGER DEFAULT 5,
    is_recurring BOOLEAN DEFAULT FALSE,
    recurrence_rule TEXT,
    parent_id UUID,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_appointments_user_id ON appointments(user_id);
CREATE INDEX idx_appointments_time_range ON appointments(start_time, end_time);
CREATE INDEX idx_appointments_user_time ON appointments(user_id, start_time, end_time);
```

## Testing

Run the test suite:

```bash
go test ./...
```

Run with race detection:

```bash
go test -race ./...
```

## Production Considerations

1. **Database**: Use connection pooling and prepared statements
2. **Redis**: Enable persistence for lock durability
3. **Kafka**: Configure multiple brokers for HA
4. **Monitoring**: Set up alerts on conflict rates and lock wait times
5. **Scaling**: Service is stateless; scale horizontally behind a load balancer

## Troubleshooting

**Port already in use:**
```bash
# Find and kill process using port 50051
lsof -ti:50051 | xargs kill -9
```

**Database connection failed:**
```bash
# Check PostgreSQL is running
docker-compose logs postgres
```

**Kafka connection issues:**
```bash
# Verify Kafka is ready
docker-compose exec kafka kafka-broker-api-versions.sh --bootstrap-server localhost:9092
```

## License

MIT License - See LICENSE file for details

