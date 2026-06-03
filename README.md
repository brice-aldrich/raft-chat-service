# Raft Chat Service

This service is a simple room based chat service implemented based off the Raft Interview Assignment found [here](https://gist.github.com/ccampo133/4f7e0e74a372216e285575aac50cc796).

## Author

Brice Aldrich

## Tools Used:

- [Taskfile](https://taskfile.dev/): A local dev automation tool similar to Make but without the hassle.
- [gRPC](https://grpc.io/): Google RPC/Protocol Buffers
- [gRPC Gateway](https://github.com/grpc-ecosystem/grpc-gateway): A gateway to expose a gRPC as a REST service for HTTP V1
- [gnostic](https://github.com/google/gnostic-go-generator): Allows the developer to specify HTTP annotations in OpenAPIV3 format in protocol buffers.
- [buf](https://buf.build/blog/connect-a-better-grpc): Dependency management for gRPC
- [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen): Used to generate the Rest client from the OpenAPI specification.
- [entGo](https://entgo.io/): An entity framework for SQL. This is mainly just used for time on the assignment over writing the raw schema and sql with [libpq](https://github.com/lib/pq).
  - entGo does have advantages which I'll showcase for testing as you can automatically apply your SQL schema to an in memory sqLite database to unit test queries without needing full integration into postgres. This implementation doesn't include a postgres implementation of the `internal/database/connection` interface due to time.
  - entGo can also be particularly useful to add a graph layer on top of SQL, but obviously ORMs always have their consequences.
- [docker](https://www.docker.com/): Used to containerize the service.
- [docker compose](https://docs.docker.com/compose/): Used to automate the services deployment locally.
- [sqlite](https://sqlite.org/): Used as an in memory database.
- [atlas](https://atlasgo.io/): Used for database migrations which can be found under `./ent/migrate/migrations/`.

## Project Structure

```
➜  raft-chat-service git:(main) ✗ tree -d -I 'vendor'
.
├── ent
│   ├── enttest         // Generated Code
│   ├── hook            // Generated Code
│   ├── message         // Generated Code
│   ├── migrate         // Contains the SQL migration files (the actual raw SQL)
│   ├── predicate       // Generated Code
│   ├── room.           // Generated Code
│   ├── runtime         // Generated Code
│   └── schema          // Contains the database schema definition.
├── gen                 // Contains the generated grpc and rest stubs
│   ├── grpc
│   │   └── chat
│   └── rest
│       └── chat
├── internal
│   ├── config          // Contains the service configuration
│   ├── database        // Contains the database logic
│   │   ├── connection  // Contains the SQLite connection logic
│   ├── endpoint        // Contains the actual implementation of the gRPC server stub
│   ├── errs            // Contains a standardized error for the service, mainly meant to have internal errors with more detail and sanitized errors for the end user
├── openapi             // Contains the OpenAPI V3 Specification
└── proto               // Contains the protocol buffer definition for the service
```

## Local Development:

Local development, specifically the automation aspects is entirely driven by the Taskfile. To see the list of command you can run you will need to [install task](https://taskfile.dev/docs/installation).
For the purposes of just running this assignment you can run `docker compose up`.

## Testing

I did not have time to write enough unit tests to get sufficient coverage for the assignment. Usually I strive for an initial project wide target of 80%, and increase when necessary from there. That being said, I did get sufficient coverage over the database layer by running tests over an in memory SQLite database. I used the [rapid](https://github.com/flyingmutant/rapid) library to turn my unit tests into property tests. If you are unfamiliar with rapid, it will generate random data and run each test case through 100 iterations or more if specified. You can specify more by adding the flag `-rapid.checks=10_000` on the end of the normal `go test` command.

The packages written for this assessment expose interfaces to allow dependency injection for the unit tests that should be written.

Additionally, there are integration tests under `./intg_test` that just test the REST integraiton as that was the desired protocol of the assessment, even though gRPC is also supported. The integration tests cover the following requirements from the assessment:

1. Create two chat rooms.
2. Send several messages to each room from different senders.
3. Retrieve messages from each room and verify they appear in order. -> This is tested at the datbase level as well
4. Verify messages from one room don't appear in another.

The database tests mentioned before go into more specific test cases around pagination ordering, and error handling.

To run the integration tests and unit tests seperatley you can do the following requirements from the assessment:

- Unit: `go test -v -run=Unit ./...`
- Integreation: `go test -v -run=Intg ./...`

## Changes and Improvements

- In the assessment instructions it wants the URL parameters to be `{roomId}`. It's generally good practice to not expose sequential ids of records to the frontend, as it allows a malicious users to easily guess adjacent records. Instead the url parameter uses `room_uuid`.
- For `GET /rooms/{room_uuid}/messages`, I expanded the capability to specify the limit as long as it's not less than 1 or greater than 20, with the default being 20.
  - In addition to that, I allowed the user to specify the order, ascending or decending, with decending being the default to address the "latest messages" requirement.
- I also included the ability to `GET /rooms`.
- For both `GET /rooms` and `GET /rooms/{room_uuid}/messages`, I implemented basic cursor pagination which uses generics underneath.

## Documentation

The REST API documentation is generated from the OpenAPI spec found under `./openapi` to `./docs`.

## Infra and Production Readiness

- The first thing to do to make this production ready is to switch away from SQLite to a SQL variant supported by cloud infrastructure like PostgreSQL.
- If read and write loads aren't known in advance, AWS Aurora with an RDS proxy for connection pooling would be an ideal solution. Otherwise, you could get away with a preprovisioned RDS instance to save money. Read and Write replicas may be needed in other regions to ensure SLAs.
- If the project were to never expand past the functionality asked for in the assessment, it may even make sense to switch to DynamoDB because the access patterns are known in advance.
- The service would likely offer bi-directional message streaming in the future, which makes it not suitable for a lambda. It would ideally be deployed to AWS EKS or Fargate depending on budget and SRE maintainance requirements.
- Messages lost due to unexpected interuptions or internal failures would need to be deadletter queued for retries.
- The entire service needs OpenTelemetry (spans, metrics, etc).
- The service is missing authentication and authorization entirely.
- The service would likely want to support the combination of offset and cursor pagination. Cursor pagination is limitedly offered in this implementation. Offset pagination can be horribly inefficient depending on how deep the offset is. Offseting from a cursor can bring the best of both worlds.
- The service would need per-user / per-tenant level rate limiting as well higher level forms.
- The service would need an ingress which would depend largely on how it's deployed.
  - Fargate -> API Gateway
  - EKS - Istio/Linkerd/NameYourMesh
  - The service is missing readiness and liveness endpoints.
- CI/CD that has vulneability, security checks, unit/property tests, integration testing, potentially fuzzy testing, etc.
- Chaos tests for infra are needed if there are strict SLAs.
- Load testing on both the infastructure and the service itself might potentially be needed as well.

## Final Notes:

- I took close to 3.5 hours to showcase, hopefully, a little more than you were expecting.
  - Some of the boilerplate code I was able to steal from my own personal projects to speed up the process.
- I wanted to actually use `minikube` to deploy this locally, but I thought it might be a bad experience for the reviewer. I planned to automate the deployments with `helm` and `task` but didn't want you guys to have to install a bunch of extra tools to get going. It also wouldn't be advantegous right now because you could only have one replica with the storage layer being an in memory sqLite db.
- I used entGo to speed up the prototype from a storage perspective, but using [libpq](https://github.com/lib/pq), would reduce bloat. In hindsight, the schema was simple, so probably not the best choice here.
- I also wanted to setup open telemetry and spans and have it as apart of the local dev stack, but time won't permit it.
- One of the requests of the assessment was to consider thread safety for concurrent posts. I assume this was under the impression that the implementation would include an in memory variable to store the data. If that were the case you would need to protect it with a mutex and or channels. In the case of this implementation, database transactions enforce concurrent safety around the data.
