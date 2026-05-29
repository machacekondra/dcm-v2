# Architecture

This document describes the communication architecture between the DCM server and agents.

## Component Overview

```
                         Operators / CI / CLI
                                │
                         HTTP REST API (:8080)
                       POST /api/v1/tasks
                       GET  /api/v1/tasks
                       GET  /api/v1/agents
                                │
                ┌───────────────▼───────────────┐
                │          DCM Server            │
                │                                │
                │  ┌──────────┐  ┌────────────┐  │
                │  │ HTTP API │  │  gRPC API   │  │
                │  └────┬─────┘  └──────┬─────┘  │
                │       │               │         │
                │       └───────┬───────┘         │
                │               │                 │
                │       ┌───────▼───────┐         │
                │       │  State Store  │         │
                │       │  (in-memory)  │         │
                │       └───────────────┘         │
                └───────────────┬─────────────────┘
                                │
                         gRPC (:9000)
                                │
              ┌─────────────────┼─────────────────┐
              │                 │                  │
     ┌────────▼─────┐  ┌───────▼──────┐  ┌───────▼──────┐
     │    Agent      │  │    Agent     │  │    Agent     │
     │  env=staging  │  │  env=prod   │  │  env=edge   │
     │  types=[vm,   │  │  types=[vm, │  │  types=[vm] │
     │   container]  │  │   cluster]  │  │              │
     └──────────────┘  └──────────────┘  └──────────────┘
```

## Connection Lifecycle

### 1. Agent Registration

When an agent starts, it establishes a gRPC connection to the server and registers itself.

```
Agent                                          Server
  │                                              │
  │──── grpc.NewClient(server:9000) ────────────>│
  │                                              │
  │──── Register(AgentInfo) ────────────────────>│
  │     {id, environment, hostname,              │
  │      service_types, credentials}             │
  │                                              │
  │<──── RegisterResponse ──────────────────────│
  │      {accepted: true, heartbeat_ttl: 15}     │
  │                                              │
```

The server stores the agent in its in-memory state with status `ready`.

### 2. Heartbeat Loop

After registration, the agent sends periodic heartbeats every 10 seconds. The server marks agents as `disconnected` if no heartbeat is received within 30 seconds.

```
Agent                                          Server
  │                                              │
  │──── Heartbeat({agent_id}) ──────────────────>│  every 10s
  │<──── {ok: true} ────────────────────────────│
  │                                              │
  │──── Heartbeat({agent_id}) ──────────────────>│  every 10s
  │<──── {ok: true} ────────────────────────────│
  │                                              │
  :                                              :
  │                                              │
  │          (no heartbeat for 30s)               │
  │                                              │── agent.Status = "disconnected"
  │                                              │
```

### 3. Task Watch (Server-Side Streaming)

The agent opens a long-lived server-streaming RPC to receive tasks for its environment. The stream stays open until the agent disconnects.

```
Agent                                          Server
  │                                              │
  │──── WatchResourceTasks({env}) ──────────────>│
  │                                              │
  │<──── pending task 1 ────────────────────────│  (existing pending tasks)
  │<──── pending task 2 ────────────────────────│
  │                                              │
  :          (stream stays open)                 :
  │                                              │
  │<──── new task ──────────────────────────────│  (pushed when created)
  │                                              │
```

On disconnect, the agent reconnects with exponential backoff (1s, 2s, 4s, ... up to 60s).

### 4. Task Creation and Routing

When a task is created (via HTTP or gRPC), the caller only specifies a `service_type` and `params`. The server resolves the environment automatically:

```
Operator                    Server                           Agent
  │                           │                                │
  │── POST /api/v1/tasks ───>│                                │
  │   {service_type: "vm",   │                                │
  │    params: {cpu: "4"}}   │                                │
  │                          │                                │
  │                          │── find agents with             │
  │                          │   service_type == "vm"         │
  │                          │   and status == "ready"        │
  │                          │                                │
  │                          │── pick one randomly ──>        │
  │                          │   (env = "staging")            │
  │                          │                                │
  │                          │── store task with              │
  │                          │   env = "staging"              │
  │                          │                                │
  │                          │── notify watchers ────────────>│  (via channel)
  │                          │                                │
  │<── 201 {task} ──────────│                                │
  │                          │                                │
```

### 5. Task Execution

When the agent receives a task through the watch stream, it executes it via a provider matched to the task's service type.

```
Agent                                          Server
  │                                              │
  │  (received task via watch stream)            │
  │                                              │
  │──── UpdateTaskStatus ───────────────────────>│
  │     {task_id, status: STARTED}               │
  │                                              │
  │  (provider executes task...)                 │
  │                                              │
  │──── UpdateTaskStatus ───────────────────────>│
  │     {task_id, status: SUCCEEDED,             │
  │      outputs: {vm_id: "..."}}                │
  │                                              │
```

## State Store

The server maintains all state in memory using a thread-safe store:

```
┌─────────────────────────────────────────────┐
│                State Store                   │
│                                              │
│  agents map[agentID] -> AgentInfo            │
│    - ID, Environment, Hostname               │
│    - ServiceTypes, Credentials               │
│    - Status (ready / disconnected)           │
│    - LastHeartbeat                            │
│                                              │
│  tasks map[taskID] -> ResourceTask           │
│    - ID, Environment, ServiceType, Params    │
│    - Status (pending/started/succeeded/failed)│
│    - AssignedAgent, Outputs                  │
│                                              │
│  watchers map[environment] -> []chan Task     │
│    - Channels for push-based task delivery   │
└─────────────────────────────────────────────┘
```

## Port Summary

| Port | Protocol | Purpose |
|------|----------|---------|
| `:8080` | HTTP | REST API for operators, CI, and external tools |
| `:9000` | gRPC | Agent communication (register, heartbeat, watch, status updates) |

## Scheduling (Current and Future)

**Current:** When multiple agents support the requested service type, one is selected at random.

**Planned:** The scheduler will consider additional factors:
- Resource availability (CPU, memory, storage)
- Cost optimization
- Data sovereignty and locality constraints
- Agent load balancing
