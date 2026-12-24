# Homework 2: Substrate internals, own harness, workflow graph

All Day 2 labs, L2.1 to L2.5 including the optional L2.5, run on 24 December 2026 on the Platform from Day 1. Every checkpoint is met. The L2.4 homework, a LoopBack edge from `approve` to `prepare` on `retry`, is in [L2.4-workflow-loopback](L2.4-workflow-loopback) and passes its tests.

## Results

| Lab | Checkpoint | Result | Evidence |
|---|---|---|---|
| L2.1 Trace an Agent | Revision, image, pool, Actor state written down | Met | [trace](evidence/L2.1-trace.txt), [schemas](evidence/L2.1-explain.txt), [Substrate](evidence/L2.1-substrate.txt), [Session](evidence/L2.1-session.txt) |
| L2.2 Harness and template | S1 keeps its revision, S2 gets the new one | Met | [setup](evidence/L2.2-setup.txt), [pinning](evidence/L2.2-pinning.txt), [broken reference](evidence/L2.2-broken-ref.txt) |
| L2.3 `byo` harness, part A | Build and tests pass; the Agent answers and remembers after a suspend | Met, with the published image; build needs `CGO_ENABLED=0` here ([why](#problems-and-differences-from-the-lab-text)) | [build](evidence/L2.3-build-test.txt), [deploy](evidence/L2.3-deploy.txt), [chat](evidence/L2.3-chat.txt) |
| L2.3 part B, tool and guard | `default` is described, `kube-system` is blocked | Met | [chat](evidence/L2.3-chat.txt), [screenshot](screenshots/kagent-L2.3-guard.png) |
| L2.3 B1, MCP toolset | none | Design only, not run | |
| L2.4 part A | 10 tests pass, `refund issued` after `yes` | Met | [output](evidence/L2.4-part-a.txt), [validator errors](evidence/L2.4-validator.txt) |
| L2.4 step 4, homework | A conditional LoopBack edge, with a test | Met | [code](L2.4-workflow-loopback/main.go), [tests](L2.4-workflow-loopback/loopback_test.go), [output](evidence/L2.4-loopback.txt) |
| L2.4 B1, LLM node | Four inputs take the right route | Met | [output](evidence/L2.4-llm-node.txt) |
| L2.4 B2 loop, B3 tool node | none | Design only, not run | |
| L2.5 pi-go (optional) | Two turns in one Session; gap checklist | Met; [checklist](#gap-checklist) | [deploy](evidence/L2.5-deploy.txt), [chat](evidence/L2.5-chat.txt), [sandbox probe](evidence/L2.5-probe.txt), [egress](evidence/L2.5-egress.txt) |

Traces of L2.1, L2.3 and L2.5: [L2-traces.txt](evidence/L2-traces.txt). Cleanup: [cleanup.txt](evidence/cleanup.txt).

## Environment

| | |
|---|---|
| Machine | macOS arm64, 8 CPUs, 16 GiB; Docker has 12 GiB |
| Cluster | kind, node `v1.37.0`, one worker in `kagent-default` |
| Platform | kagent `1.0.2`, Substrate `1.0.1`, agentgateway `v1.8.1`, as in `platform-lock.json` |
| Model | Anthropic `claude-haiku-5-5` through agentgateway |
| Trace store | Phoenix, project `kagent` |
| Go | `1.27.5`, ADK Go `v2.9.1` |

Each time below is one run, not a benchmark. The evidence files record the load average.

## L2.1 Trace an Agent down to its Actor

`assistant` was Ready 20 seconds after the apply. The Actor was polled during one turn:

```
11:57:14  ACTOR_STATE_SUSPENDED worker: <none>
11:57:14  ACTOR_STATE_RUNNING worker: kagent/kagent-default-7965d96fb5-thzdn
11:57:16  ACTOR_STATE_SUSPENDING worker: kagent/kagent-default-7965d96fb5-thzdn
11:57:17  ACTOR_STATE_SUSPENDED worker: <none>
```

The `ate-api-server` log also shows the golden Actor: created, resumed, suspended and deleted in about 5 seconds, before the first Session existed.

**B2 answers.** The Harness selects the `kagent` runtime. It has no `workload` block, so the controller chooses the image. The pool uses the class `gvisor`, which resolves to the SandboxConfig `gvisor-default`.

**Checkpoint**

1. `latestSuccessfulRevision`: `579c102e06b9cb00f4ee70de39c570f8950e3d32f0692a687e141dc00b5824cc`
2. `workloadImage` digest: `sha256:b30410d8b267e570db18343feda6582766da1feb64d337ba398bd416da247692`
3. WorkerPool and class: `kagent-default`, `gvisor`
4. Actor after the reply: `session-01a2a7b2-9de5-721c-96c1-3dfc31ceb2db`, `ACTOR_STATE_SUSPENDED`
5. A missing model config shows in the Agent's `status.conditions`. L2.2 step 5 shows it: `ResolvedRefs=False ReferenceResolutionFailed`.
6. `kubectl get actor` finds nothing because Actors are not CRDs. Only the Substrate control plane knows them, so `kubectl ate` is needed.
7. Process memory does not survive a suspend.

![Phoenix: one trace from the A2A request to the model call](screenshots/phoenix-L2.1-managed-trace.png)

## L2.2 Custom Harness and shared AgentTemplate

`support-a` and `support-b` use the same template `support-persona` and the same Harness `day2-kagent`, on their own pool `day2-pool`. They still have two different revisions.

```
S1 preparedRevision: 3a41deef3b38...   say hi -> Hi there! How can I help you today? [v1]
S2 preparedRevision: a2d6fc9ba627...   say hi -> Hi there! How can I help you today? [v2]
RESULT: pinned. S1 kept its revision, S2 got the new one.
```

A second run gave the same revision for `[v2]`, because a revision is a hash of the content.

**Broken reference.** With `modelConfig: does-not-exist`, `desiredRevision` became empty and `Ready` became `False`, but `latestSuccessfulRevision` did not change. A new Session still started on that revision and answered. Both Agents were Ready again after the restore.

**Why does a failed edit not break existing Sessions?** A Session stores the revision it was created on, and that revision is already compiled and has its golden snapshot. A failed compile produces no new revision, so there is nothing to replace the old one.

## L2.3 A `byo` harness in ADK Go

The image is the published one, pinned by digest. I did not build or push an image.

```
IMAGE_REF=ghcr.io/dimetron/agent-platform-course/day2-adk-byo@sha256:62db18eaac9d80104f386a656dfc7aa6f2284d9902be094c5c86900cb3e78831
```

- **Refused as intended:** the raw file fails on `spec.workload.image: Invalid value: "REPLACE_IMAGE_REF"`.
- **Deploy:** Ready 9 seconds after the apply; `workloadImage` equals `IMAGE_REF`.
- **Memory:** after "My name is Ada." the Actor was suspended. The next turn answered "Your name is Ada." The worker log has `durable session store` with a sqlite file on `/data`.
- **Guard:** `default` returned the canned summary. For `kube-system` the model received the guard's error instead of the tool's result:

![The guard's error map in the kagent UI](screenshots/kagent-L2.3-guard.png)

**What does `app.New` give a BYO author?** The A2A server, the wrapper around kagent's TaskStore and `/readyz`. The loop stays mine: model client, tools, callbacks and session service.

**Why must the controller and image versions match?** The controller writes the bootstrap bundle, and the code inside the image reads it. If the two disagree about its format, the runtime does not start correctly.

**Why is the guard not authorization?** It stops the model from calling the tool, not a caller. Other code in the pod can do the same thing without passing the callback. Authorization belongs in the gateway.

**State.** The key `last_namespace` cannot be read from outside the Actor. Only the unit test `TestToolRunsAndWritesState` shows it.

## L2.4 Workflow graph

### Part A

The 10 tests pass. The console gave `refund issued`, `refund declined`, `bug queue: the app crashed` and `general queue: hello`. I also made each of the four mistakes by hand in a copy of `main.go`:

| Mistake | Answer of the validator |
|---|---|
| Two unconditional edges into a non-join node | `non-JoinNode fan-in is not yet supported: node "gather" has 2 unconditional incoming edges` |
| `approve -> prepare` with no route | `unconditional cycle detected: "prepare"` |
| Classifier in `ModeTask` | `Agent "classify" has mode='task' and cannot be used as a workflow graph node` |
| A node that START does not reach | `nodes not reachable from start node: "orphan"` |

**Two rules I must enforce myself:** exclusive routes should not converge on a shared node, and every fan-out should end in a join.

**Why does this graph not run on the managed kagent harness?** That harness runs an LlmAgent tree built from `ADKConfig`, not a graph. To host the graph on kagent, it has to be shipped as a `byo` image.

### Step 4, homework: LoopBack on `retry`

```mermaid
flowchart LR
  P[prepare] --> PO[check_policy] --> J{{gather}}
  P --> HI[check_history] --> J
  J --> A[approve: HITL]
  A -- decided --> F[finish_refund]
  A -- retry --> P
```

In the lab, `approve` only asks and stops, and ADK passes the reply straight to `finish_refund`. So `approve` never sees the reply and cannot choose a route. The changes:

- **Re-entry node.** `approve` has `RerunOnResume` and uses `workflow.ResumeOrRequestInput`. It runs again after the reply and emits the route `retry` or `decided`.
- **Two conditional edges** leave `approve`. A test removes the route from the back-edge and gets `ErrUnconditionalCycle`.
- **Interrupt ID per round.** A counter in session state is part of the ID, so an old `retry` cannot answer the next question.
- **The request is kept in state.** On `retry`, `prepare` gets the customer's text again, not the word "retry".

The code sets no limit on the rounds, because each round waits for a person.

```
$ printf 'refund for invoice 42\nretry\nyes\n' | go run . console
Agent -> Approve refund? (policy: ... | history: ...) Answer yes, no or retry.
Agent -> Approve refund? (policy: ... | history: ...) Answer yes, no or retry.
Agent -> refund issued
```

The five new tests count how often each node ran: every round runs both checks, the join and the question exactly once. The lab's 10 tests still pass. To run them: `cd homework/hw2/L2.4-workflow-loopback && go test -v ./...`

### Part B1: an LLM node

Without a virtual key the call failed with `401 Unauthorized`. With it:

| Input | Output |
|---|---|
| `refund for invoice 42`, `yes` | `REFUND`, then `refund issued` |
| `refund for invoice 43`, `no` | `REFUND`, then `refund declined` |
| `the app crashed` | `BUG` |
| `what are your opening hours?` | `OTHER` |

The off-script case is covered by the test `TestLLMClassifierOffScriptFallsToOther`, with a fake model.

**Why is the label normalised in code?** The model can answer with other words, case or punctuation. A route must be one of the known keys, so everything unexpected becomes `OTHER`.

**Who decides?** Keyword routing: the code. LLM router: the model picks the label, the code maps it to a route. Refinement loop (B2, design): the model decides to revise, the code sets the limit. Approval step: the human.

## L2.5 pi-go as a `byo` harness

`day2-pi-go` (pi-go `v0.4.8`) was Ready 50 seconds after the apply. It answered `OK`, was suspended, and then answered "You asked me to remember the word **pelican**." The Harness `env` holds `KAGENT_TASK_STORE_ADDRESS`, `PI_MODEL` and `PI_BASE_URL`, and no key.

### Gap checklist

| Contract item | Result | Note |
|---|---|---|
| Digest-pinned image + explicit command | Pass | `pi-go-kagent@sha256:54e85eba...`, command `pi a2a` |
| Bootstrap bundle consumed (`/config`) or ignored | **Fail: ignored** | `/config` does not exist in the sandbox. pi-go's golden Actor never called `GetBootstrapConfig`; those of the other lab Agents did |
| TaskStore calls succeed (task found on the second turn) | Pass | `CreateTask`, `GetTask`, `UpdateTask`, `SettleTask`: all gRPC status 0 |
| `/readyz` on 8081 only after A2A listens | Unknown | `/readyz` answers 200 on 8081 while pi-go runs. The order at start was not checked |
| The conversation survives suspend | Pass | "pelican" after a suspend; pi-go keeps its sessions in `/data` |
| Model traffic goes through agentgateway | Pass | One `POST /v1/chat/completions` span with status 200 per turn, in Phoenix |
| The agent's own telemetry reaches the trace store | **Fail** | No `invoke_agent` or `generate_content` span |
| Egress: only the hosts in the EgressPolicy resolve | Pass, for the hosts tried | The gateway and the controller resolve. Phoenix, the Kubernetes API, `api.anthropic.com` and `example.com` do not |
| MCP tools from a template reach the runtime | Unknown | The lab template has no tools, so this was not tested |

One result of the ignored bundle: the Agent's `systemPrompt` has no effect. The prompt recorded in Phoenix is pi-go's own and does not contain the text from the template.

![Phoenix: a pi-go turn has only the gateway's spans](screenshots/phoenix-L2.5-pi-go-trace.png)

The L2.3 image behaves the same way in Phoenix: only the gateway's spans, in a trace that is not linked to the Session. I matched them to the turns by time.

## Problems and differences from the lab text

- **kagent 1.0.2, not 1.0.1.** I followed the lock file and compiled L2.3 against kagent `v1.0.2`. The published image is built against `v1.0.1` in CI and worked with the 1.0.2 controller in every step I ran.
- **Phoenix instead of Langfuse.** The same spans are visible there.
- **L2.3 did not link with cgo on this machine.** The installed linker cannot read the macOS 27 SDK (`unknown architecture`). With `CGO_ENABLED=0`, which the lab's Dockerfile also uses, build, vet and tests pass.
- **L2.1 `explain.sh` fails with the bash 3.2 of macOS.** It stops after the first heading, because this bash cannot parse the `case` inside `$( )`. A copy with `(workerpool*)` and `(*)` as patterns prints all seven sections.
- **L2.1 B4: the `Handle RPC` lines are in `ate-api-server`.** `ate-controller` has none. Its log repeats a warning that no OpenTelemetry endpoint answers on port 4317.
- **L2.3 step 4: the refused raw file still creates the Agent.** Only the Harness and the EgressPolicy are rejected. I deleted that Agent before `apply.sh`.
- **The Cleanup section misses one object:** the EgressPolicy `adk-go-byo-gateway` from L2.3. I deleted it too.
- **Phoenix's own evaluators get `400`** when they score chats through the gateway. This is not part of the labs and did not affect them. I did not look for the cause.

After the cleanup only Platform objects are left, `hello` is Ready, and all 27 Applications are Synced and Healthy. No file under `course/` was changed.
