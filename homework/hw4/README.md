# Homework 4: observability, evals, operations

Day 4 labs, L4.1 to L4.6, run on 24 December 2026 on the Platform from Day 1.

## Results

The required homework is L4.3. Its runbook is right below this table.

| Lab | Checkpoint | Result | Evidence |
|---|---|---|---|
| **L4.3** | A runbook with a first signal, command, fix and time to detect; one drill from the trace alone | Met: all eight drills | [1](evidence/L4.3-drill1.txt), [2](evidence/L4.3-drill2.txt), [3](evidence/L4.3-drill3.txt), [4](evidence/L4.3-drill4.txt), [5](evidence/L4.3-drill5.txt), [6](evidence/L4.3-drill6.txt), [7](evidence/L4.3-drill7.txt), [8](evidence/L4.3-drill8.txt) |
| L4.1 steps 1-7 | One linked trace, tokens, cost, at least two scores | Met; **the two answer judges fail on this model** | [output](evidence/L4.1-steps.txt), [trace](screenshots/phoenix-L4.1-trace.png), [gateway span](screenshots/phoenix-L4.1-gateway.png) |
| L4.1 step 8 | Content capture off, then on | Met; **a Session from before the change keeps capturing** | [output](evidence/L4.1-step8.txt), [screenshot](screenshots/phoenix-L4.1-capture-off.png) |
| L4.2 part A | Exit 0, then exit 1 | Met | [output](evidence/L4.2-part-a.txt) |
| L4.2 parts B, C | The gate in CI, the nightly run | Not run: the Platform has no in-cluster runner | |
| L4.4 steps 1-2 | A merged one-line bump with its sync result | Met; **Phoenix was down for about 7 minutes after it** | [read-only steps](evidence/L4.4-read-only.txt), [bump](evidence/L4.4-bump.txt) |
| L4.4 step 3 | Rollback through Git | Not run: Phoenix recovered on 15.0.2 and stays there | |
| L4.4 steps 4-6 | CA rotation plan with the real date, restore order, risk entry | Written; design only, not run | [dates and backups](evidence/L4.4-read-only.txt) |
| L4.5 part A | Tests, four refused documents, two of my own | Met | [output](evidence/L4.5-part-a.txt) |
| L4.5 part B | Three branches, trace, suspend and resume, a broken document | Met on the Platform's own Agent; no image was built | [output](evidence/L4.5-part-b.txt), [screenshot](screenshots/phoenix-L4.5-llm-router.png) |
| L4.5 part C | `workflowFrom` | Not run: needs a separate cluster | |
| L4.6 offline | Tests, `-stub` run, exercises 1 to 3 | Met | [output](evidence/L4.6-offline.txt) |
| L4.6 live run | The loop against a real model | Not run: needs Langfuse; this Platform runs Phoenix | |
| Two-provider relay | none | Not run: no OpenAI key | |
| Capstone | none | Not run: optional | |

Cleanup: [cleanup.txt](evidence/cleanup.txt). Changed copies of lab files are in [L4.5](L4.5) and [L4.6](L4.6). Commands that start with `tools/` in the evidence are my own small helper scripts, which are not part of the homework.

## L4.3 Runbook

I ran all eight drills of the first table, one at a time, with cleanup and a health check between them. "Time to detect" is from the fault to the moment the signal could be read, with a script polling every 1 to 2 s. A person needs longer.

| # | Symptom | First signal | Command that showed it | Cause | Fix | Time to detect |
|---|---|---|---|---|---|---|
| [1](evidence/L4.3-drill1.txt) | Agent not Ready | `ResolvedRefs=False`, `resolve ModelConfig "kagent/no-such-model-config": not found` | `kubectl -n kagent describe agent zz-drill-model` | The Agent names a ModelConfig that does not exist | Name an existing ModelConfig, or create this one | under 1 s |
| [2](evidence/L4.3-drill2.txt) | Agent not Ready | `ResolvedRefs=False`, `resolve Harness "kagent/no-such-harness": not found` | `kubectl -n kagent describe agent zz-drill-harness` | The Agent names a Harness that does not exist | Name an existing Harness | under 1 s |
| [3](evidence/L4.3-drill3.txt) | Agent not Ready | Agent: `ResolvedRefs=False`, `secret zz-drill-no-such-secret not found`. ModelConfig: `APIKeySecretNotFound` | `kubectl -n kagent describe agent zz-drill-nokey`, then `describe modelconfig zz-drill-nokey` | The ModelConfig names a Secret that does not exist | Create the Secret with the key named in `apiKeySecretKey` | 1 s |
| [4](evidence/L4.3-drill4.txt) | Agent is **Ready**, every turn fails | Span `POST /v1/chat/completions`: `error.type=APIKeyAuth`, status `401` | Phoenix, project `kagent`, the Session's trace | The gateway does not know the agent's virtual key | Point the ModelConfig at a valid virtual key (tried: the next turn answered) | 7 s after the message was sent |
| [5](evidence/L4.3-drill5.txt) | Agent not Ready, and the status gives no cause | Worker log: `agents[0].edges[0].to: unknown node "nowhere"` | `kubectl -n kagent logs deploy/kagent-default --all-pods --all-containers --since=10m \| grep 'unknown node'` | The workflow document has an edge to a node that does not exist | Correct the edge; validate the document before applying it | 20 s in the log; never in the status |
| [6](evidence/L4.3-drill6.txt) | Agent not Ready | `ActorTemplateRetrying`, `GoldenActorCrashed`, `could not pull image …@sha256:0000…` | `kubectl -n kagent describe agent zz-drill-digest` | The Harness names an image digest that does not exist | Use a digest that is in the registry | 8 s |
| [7](evidence/L4.3-drill7.txt) | Application sync is `Unknown`; health still says `Healthy` | `ComparisonError`, `unable to resolve 'v0.0.0-no-such-tag' to a commit SHA` | `kubectl -n argocd describe application zz-drill-sync` | `targetRevision` does not exist in the repository | Set a revision that exists | 3 s |
| [8](evidence/L4.3-drill8.txt) | The turn breaks off; the next one says `resource conflict` | Client: `server closed the stream without sending trailers`. Then the Actor is `ACTOR_STATE_CRASHED` | `kubectl ate get actors -a kagent` | The worker pod was deleted during the turn | `kagent agent session delete <id> --force`, then a new Session | client: 2 s; Actor: 4 s |

Only the fix of drill 4 was tried, and in drill 8 the way out. The other fixes follow from the message and were not applied.

**Drill 1, asking the agent.** `k8s-agent` named the same cause as the condition, word for word: `resolve ModelConfig "kagent/no-such-model-config": not found`. It added what the condition does not say: the two ModelConfigs that exist and a `kubectl edit` command. It changed nothing. It reads objects and events, not pod logs, so it could not find the cause of drill 5.

**Drill 4, from the trace alone.** I wrote this before I opened the client's output:

- Error type `APIKeyAuth`, status `401`, message `api key authentication failure: invalid credentials`, on the gateway's own span, 11 ms.
- `generate_content` took 126 ms and ended with finish reason `error`.
- Provider: none. The trace has no span for a call to a provider, so the gateway refused the request itself. The wrong key is the agent's virtual key, not the provider key.

The client then showed `401 Unauthorized`, which does not say who refused.

**Drill 8.** A new worker was Ready 14 s after the kill. The Session still showed `READY` while it could not take a turn. Reverting the Actor made it `SUSPENDED`, but the Session kept answering `resource conflict`, and a plain delete was refused.

**What I take from it.** Read the first False condition. If it names no object, read the worker log. If the Agent is Ready, read the trace. Do not trust `Healthy` in ArgoCD without looking at the sync status.

The older drills further down in the lab were not run.

## Environment

| | |
|---|---|
| Machine | macOS arm64, 8 CPUs, 16 GiB; Docker has 12 GiB |
| Cluster | kind, node `v1.37.0`, one Substrate worker |
| Platform | kagent `1.0.2`, Substrate `1.0.1`, agentgateway `v1.8.1`, as in `platform-lock.json` |
| Trace store | Phoenix `23.1.0`, chart `15.0.1`; `23.2.0`, chart `15.0.2` after the L4.4 bump |
| Model | Anthropic `claude-haiku-5-5` through agentgateway |
| Tools | Go `1.27.5`, Python `3.13.3`, agentevals-cli `0.13.0` |

Every time and count below comes from one run, not a benchmark.

## L4.1 One linked trace

The question "How many namespaces does this cluster have?" to `k8s-agent` made one trace, `eef91318…`, 4.1 s long ([output](evidence/L4.1-steps.txt)).

![The agent's spans and the scores on the answer](screenshots/phoenix-L4.1-trace.png)

**Checkpoint**

- **Linked spans.** `invoke_agent k8s_agent`, `generate_content` and `execute_tool` come from the agent. `POST /v1/chat/completions` and `POST api.anthropic.com:443` come from the gateway. All have the same trace ID.
- **Tokens.** Two model calls, 12,578 in and 222 out. The agent's span and the gateway's span show the same counts.
- **Cost.** 0.00137 USD for the turn (0.00033 + 0.00104), from `agw.ai.usage.cost.total` on the [gateway span](screenshots/phoenix-L4.1-gateway.png).
- **Scores.** On the answer `answer_substance = true` and `session_turn_integrity = true`; on the tool call `tool_call_failed = false`; on both gateway spans `model_call_outcome = ok`.
- **Capture.** `captureContent` in `wave6-kagent-gateway.yaml` for the agents, `attributes.add` in `tracing.yaml` for the gateway.

**The two answer judges do not work on this Platform.** I set their sampling to 1 and no score came. Phoenix logs `Error code: 400 - temperature is deprecated for this model`: `phoenix-evaluators.yaml` sends `temperature: 0`, and `claude-haiku-5-5` refuses it. With the default sampling of 0.1 this looks like normal sampling. I did not change the file, and set the sampling back to 0.1.

**Step 8, capture off and on** ([output](evidence/L4.1-step8.txt)). Each question carried a unique word. I then searched every attribute, event and status message of the trace for it.

| State | Attributes that contain the word | Token counts |
|---|---|---|
| before | 6: input and output, on the agent's span and on the gateway's span | present |
| capture off, new Session | 0 of 21 spans ([screenshot](screenshots/phoenix-L4.1-capture-off.png)) | present |
| capture on again, new Session | 6, the same as before | present |

The lab does not mention two effects:

- **An old Session keeps capturing.** A Session from before the change still wrote its text to the agent's span; only the gateway span was clean. To protect sensitive data, old Sessions must be ended too.
- **Two evaluators then report `false`.** Without text, `answer_substance` and `session_turn_integrity` failed an ordinary answer. Do not read those scores while capture is off.

## L4.2 Eval gate, part A

agentevals `0.13.0`, Python 3.13, no cluster ([output](evidence/L4.2-part-a.txt)):

```
[PASS]  tool_trajectory_avg_score  1   exit: 0
[FAIL]  tool_trajectory_avg_score  0   exit: 1
  Expected: helm_list_releases_RENAMED({})   Actual: helm_list_releases({})
```

**Checkpoint.** `tool_trajectory_avg_score` is deterministic because it compares recorded tool names and arguments with the expected ones; the same two files always give the same score. A judge metric is not, because it asks a model for an opinion, and that answer can change between calls, models and versions.

Parts B and C were not run: the Platform has no in-cluster runner.

## L4.4 Operations drill

### The bump: Phoenix chart 15.0.1 to 15.0.2

**The lock file** pins 21 charts, 10 images and 2 harness images ([list](evidence/L4.4-read-only.txt)). It is a values file of the root Application, so a chart version there becomes the `targetRevision` of that chart's Application. No other file reads `ociDigest`: for charts it is a record, not a check.

**The pull request** in the cluster's Gitea changed one line. The chart is a patch, but the application inside it is a minor: Phoenix 23.1.0 to 23.2.0. Before the merge I checked that no migration or schema file differs between the two versions, and copied the database ([output](evidence/L4.4-bump.txt)).

| Time (UTC) | Event |
|---|---|
| 21:17:48 | Pull request merged |
| +288 s | ArgoCD applied it, by its own polling |
| 21:22:50 | New pod created; Phoenix answers HTTP 503 from here |
| 21:23 to 21:29 | Three starts, each killed by the startup probe |
| 21:30:03 | The fourth start is Ready; later all 27 Applications are Synced and Healthy |

**The problem: Phoenix restarted three times and was down for about 7 minutes.** Kubernetes allows it 30 s to start (startup probe, 30 tries, one per second). The first three starts needed 66, 42 and 40 s. The log shows no error: Phoenix was only too slow. The fourth start needed 29 s, so it passed by about a second, without any change from me. The next restart can fail in the same way. The fix would be a longer startup limit in the Platform's Phoenix values; I did not try it. I also did not test whether 23.1.0 starts faster on this machine.

ArgoCD said only `Synced` and `Progressing` during this time. The cause was in the pod's events: `failed startup probe, will be restarted`.

**The data is intact.** The schema revision is the same, all 2678 traces from the copy are still there, and the oldest one opens through the API. Whether traces sent during the outage were lost is unknown.

**The rollback was not run.** I left Phoenix on 15.0.2. From the log, one thing would remain after a Git revert: 23.2.0 wrote its new model price list to the database (10 models added, 2 updated).

### CA rotation plan (design only, not run)

All five CA pools end on **23 December 2027**, the first at 21:16:04 GMT ([dates](evidence/L4.4-read-only.txt)).

| Secret | Namespace | Ends (GMT) |
|---|---|---|
| `service-dns-ca-pool` | `podcertificate-controller-system` | 23 Dec 2027, 21:16:04 |
| `pod-identity-ca-pool`, `postgres-ca-pool` | `podcertificate-controller-system` | 21:16:05 |
| `actor-id-ca-pool`, `egress-mitm-ca-pool` | `ate-system` | 21:16:06 |
| `actor-id-ca-certs` (a copy of the CA in `actor-id-ca-pool`) | `ate-system` | 21:16:06 |
| `actor-id-jwt-pool` | `ate-system` | holds no certificate |

- **Reminder:** 24 October 2027, 60 days before. Rehearse on a throwaway cluster first.
- **Steps:** announce a maintenance window; let every Actor suspend; back up the seven Secrets and the databases; delete the six CA Secrets, not the JWT pool; sync `substrate-bootstrap`, whose Job creates only what is missing; restart the Substrate, CloudNativePG and kagent workloads; check the new dates and run one turn of `hello`.
- **It is a hard switch, not an overlap.** `kubectl ate admin` has `make-ca-pool`, but no command that adds a second CA. Only the JWT pool has add, activate and remove. Until a pod restarts, old and new certificates do not trust each other.
- **Unknown:** whether a Session suspended before the rotation resumes after it. The rehearsal must answer this.

### Backups and restore order (design only, not run)

No backup exists: four CNPG Clusters, no `Backup`, no `ScheduledBackup`, no backup section in any spec. If the cluster vanished, this would be lost:

| Store | What is lost |
|---|---|
| `kagent-pg` | Sessions and their history |
| `substrate-pg` and `rustfs-data` | Actor records and their snapshots |
| `keycloak-pg` | everything in the realm that is not in Git |
| `agentgateway-pg` | the gateway's request log |
| `phoenix-data-pvc` | traces, scores, datasets, prompts |
| `gitea-data` | pull requests; the files are also in my checkout |
| Secrets | the CA and JWT pools and generated passwords; provider keys only if I have no other copy |

Restore order:

1. The Platform repository at the last good commit, with its lock file, and the provider keys.
2. kind, ArgoCD and Gitea.
3. Saved Secrets before the first sync, because the bootstrap Job keeps what it finds.
4. CRDs and operators (wave 0).
5. The CNPG Clusters from backup, with `rustfs-data` and `phoenix-data-pvc` (wave 2). `substrate-pg`, `kagent-pg` and the snapshots must be from the same moment.
6. Substrate: pod certificates, trust bundle gate, atelet, control plane (waves 2 to 5), then Keycloak (wave 5).
7. agentgateway and kagent (wave 6), routes and collector (wave 7), agents (wave 8).
8. Wait until `desiredRevision` equals `latestSuccessfulRevision` for every Agent, then send one turn to `hello`.

**Risk entries**

- GA release, alpha API (`v1alpha3`).
- No database has a backup.

## L4.5 Declarative agent

### Part A, offline

kagent `v1.0.1`, Go `1.27.5`: build, vet and all tests pass ([output](evidence/L4.5-part-a.txt)). The graph of `llm-router`:

```mermaid
flowchart LR
  START --> classify[classify: llm] --> route{route: cel}
  route -->|"QUESTION: label starts with 'question'"| q[answer_question: llm]
  route -->|"EXCLAMATION: label starts with 'exclamation'"| e[react_exclamation: llm]
  route -->|"DEFAULT: anything else"| s[comment_statement: llm]
```

An off-script label, `maybe`, took `DEFAULT` in an offline turn.

| Refused document | Rule it breaks | Message |
|---|---|---|
| `unconditional_cycle` | a cycle needs a condition | `unconditional cycle` |
| `converging_routes` | exclusive routes must not meet on a node that is not a join | `non-JoinNode fan-in` |
| `schema_mismatch` | the output type must match the next input type | `schema mismatch` |
| `fan_out_without_gather` | only one end node may produce output; refused when it runs, not at load | `multiple terminal nodes produced output` |
| mine, [a](L4.5/broken-a-tool-end.yaml) | a branch must not end on a tool | `terminal tool node emits structured output that A2A clients do not display; end the branch with a function node` |
| mine, [b](L4.5/broken-b-shared-key.yaml) | concurrent nodes must not write one key | `nodes "classify" and "classify_again" run concurrently after "START" and both write the state key "label"` |

The advice in message (a) does not fit this harness: it registers no Go function. A `cel` node is the alternative here.

### Part B, on the Platform

No image was built and no registry created. The Harness `workflow` runs the image digest of the lock file, and both Agents are Ready ([output](evidence/L4.5-part-b.txt)).

| Message | Label | Branch in the trace |
|---|---|---|
| "Where is the nearest train station?" | `question` | `answer_question` |
| "This is absolutely amazing!" | `exclamation` | `react_exclamation` |
| "Kubernetes schedules pods onto nodes." | `statement` | `comment_statement` |

- **The document arrives verbatim.** The worker log gives SHA-256 `13e925c7…`, the same as the Agent's system prompt. The harness README lists this as never run.
- **Suspend and resume.** The Actor was already suspended when I first looked after the turn, not after about 35 s as in the lab. The next message in the same Session was answered after 4 s.
- **Broken on purpose.** A throwaway Agent with [converging `cel` and `llm` routes](L4.5/broken-agent.yaml) stayed not Ready. After 4 s the worker log had the topology message: `non-JoinNode fan-in is not yet supported: node "polish" has 2 unconditional incoming edges`.

**In Phoenix** ([screenshot](screenshots/phoenix-L4.5-llm-router.png)) each trace shows `invoke_workflow`, `classify`, `route` and one branch. Two things differ from an ordinary agent:

- **The gateway's spans are not in the trace.** They are in traces of their own, without a parent. I found no trace propagation in the harness code, which would explain it. So cost and provider errors of a workflow agent must be looked up separately, and drill 4 could not be diagnosed from one trace here.
- **`answer_substance` marks the classifier's one-word label as `false`.** The evaluator treats every model call that ends with `stop` as a final answer.

Part C was not run: it needs a separate cluster.

## L4.6 Optimisation loop, offline

`go vet` is clean, the tests pass, and the `-stub` run accepts round 1: tuning 5 to 7, held-out 1 to 3 ([output](evidence/L4.6-offline.txt)). The live run was not done: it needs Langfuse, and this Platform runs Phoenix.

1. **Which baseline gives the loop work?** The weak one, "Classify the message.", with 0 of 10 right. The production instruction already has 7/7 and 3/3. The proposer only sees tuning failures; there are none, so the loop stops in round 1 after 10 calls and writes no patch.
2. **"Tell me a story" as a tuning item** ([copy](L4.6/loop.go)). "Kubernetes schedules pods onto nodes." is held out instead. I replayed the recorded round 1 through the rule: tuning 0 to 6, held-out 0 to 3, still **accepted**. The one failure left would now be shown to the proposer in round 2. Whether a real model then fixes it is **unknown**: the stub always returns the same proposal and gets this item right anyway.
3. **A fourth guard: no correct tuning item may regress.** It costs nothing at a baseline of 0/7 and most in the middle. Of all possible tuning results that rule 1 accepts, the guard keeps 15 of 64 at 3/7, 3 of 8 at 5/7 and 1 of 1 at 6/7. This counts outcomes, not how likely they are. The price is that a candidate which fixes three items and breaks one is refused.

Exercise 4 was skipped.

## Problems and differences from the lab text

- **Phoenix instead of Langfuse.** The lab texts of L4.1 and L4.6 use Langfuse; this Platform runs Phoenix.
- **Phoenix is slow to start** and can miss its 30 s limit after a restart (L4.4).
- **The two answer judges never score** on `claude-haiku-5-5`, because the evaluators send `temperature` (L4.1).
- **Content capture off does not reach old Sessions** (L4.1), and a workflow agent's gateway spans are in separate traces (L4.5).
- **ArgoCD needs minutes to notice a commit.** The merge was applied after 288 s. The lab gives 53 to 104 s, but for `task push`, not for a pull request.

## State after the labs

All 27 Applications are Synced and Healthy, all 8 Agents are Ready and content capture is on. Nothing named `zz-*` is left, my Sessions are deleted, and no file under `course/` differs ([cleanup.txt](evidence/cleanup.txt)). Three things differ from before:

- Phoenix runs chart 15.0.2. Gitea's lock file has that one line, and my checkout still says 15.0.1. **The next `task push` from the checkout will therefore put Phoenix back on 15.0.1.**
- The image of Phoenix 23.2.0 is on the node.
- One ActorTemplate revision of `k8s-agent` from the capture-off test remains.
