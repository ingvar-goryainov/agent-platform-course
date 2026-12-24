# Homework 3: governed traffic, identity, egress

Day 3 labs, L3.1 to L3.7, run on 24 December 2026 on the Platform from Day 1. Everything that could run with one Anthropic key and without a standalone gateway was run. Two results differ from the lab text in a way that matters: the egress gateway **does** refuse loopback, and attaching an EgressPolicy to a template **does** change a sandbox that already exists.

## Results

| Lab | Checkpoint | Result | Evidence |
|---|---|---|---|
| L3.1 parts A, B | Aliases and failover, standalone | Not run: no `agentgateway` binary and no OpenAI key | |
| L3.1 part C | Primary broken, the same request still succeeds | Met | [failover](evidence/L3.1-part-c.txt), [kagent](evidence/L3.1-kagent.txt) |
| L3.1 part D | The failed and the first successful call in the gateway UI | Met | [logs](screenshots/agentgateway-L3.1-logs.png), [401 only](screenshots/agentgateway-L3.1-logs-401.png), [by provider](screenshots/agentgateway-L3.1-analytics-provider.png), [by model](screenshots/agentgateway-L3.1-analytics-model.png) |
| L3.2 | Go MCP server, image by digest, two of three tools | Met; the digest is of the image loaded into the node, not of a registry | [local](evidence/L3.2-local.txt), [image](evidence/L3.2-image.txt), [cluster](evidence/L3.2-cluster.txt) |
| L3.3 part 1 | Two tokens, two tool lists; step 5 through kagent | Met | [rules](evidence/L3.3-part1.txt), [step 5 and expiry](evidence/L3.3-step5.txt) |
| L3.3 part 2 | A role changed through Git, both experiments | Met | [output](evidence/L3.3-part2.txt) |
| L3.3 part 3 | Read the SSO settings, sign in as `alice` | Met | [comparison](evidence/L3.3-part3.txt), [screenshot](screenshots/kagent-L3.3-sso-alice.png) |
| L3.4 steps 1-4 | Blocked, then allowed; a missing policy is reported | Met | [steps](evidence/L3.4-steps.txt), [existing sandbox](evidence/L3.4-existing-sandbox.txt) |
| L3.4 step 5 | Header injection with a placeholder | Partly: the policy is admitted; its origin is an example host, so no request was made | [output](evidence/L3.4-credential.txt) |
| L3.4 known gaps | Egress loopback and resume probes | Recorded | [loopback](evidence/L3.4-probe-loopback.txt), [resume](evidence/L3.4-probe-resume.txt) |
| L3.4 Platform rules | Find no `*`, find the metadata NetworkPolicy | Partly: no `*`; **the NetworkPolicy was not found** | [output](evidence/L3.4-platform-rules.txt) |
| L3.4 Go and Java templates | A package download from the sandbox | Go: met. Java: the template is Ready but TLS fails until the JVM gets the trust bundle | [output](evidence/L3.4-go-java.txt) |
| L3.5 | A2A through the gateway with curl and the Go client | Met | [route](evidence/L3.5-route.txt), [curl](evidence/L3.5-curl.txt), [Go](evidence/L3.5-go.txt) |
| L3.5 negative tests | Each must fail or be impossible | Partly: **the token audience is not checked** | [output](evidence/L3.5-negative.txt) |
| L3.6 On the Platform | The six steps and the token rotation | Met | [steps](evidence/L3.6-platform.txt), [rotation](evidence/L3.6-rotation.txt) |
| L3.6 book sections, OpenBao | none | Design only, not run | |
| L3.7 part 1 | Nine tests, three scenarios, four questions | Met | [output](evidence/L3.7-part1.txt) |
| L3.7 part 2 | none | Design only, not run | |

Cleanup: [cleanup.txt](evidence/cleanup.txt). Changed copies of lab files are in the folders `L3.1` to `L3.6` here. The evidence shows calls to `tools/*.sh`: small helper scripts of mine around `kubectl`, `kagent` and `curl`. They are no longer in this folder; commit `dfb41aa` has them, with paths I made relative after the runs.

## Environment

| | |
|---|---|
| Machine | macOS arm64, 8 CPUs, 16 GiB; Docker has 12 GiB |
| Cluster | kind, node `v1.37.0` |
| Platform | kagent `1.0.2`, Substrate `1.0.1`, agentgateway `v1.8.1`, Keycloak `26.8.3`, as in `platform-lock.json` |
| Egress gateway | `atenet-egress`, image agentgateway `v1.7.0` |
| Model | Anthropic `claude-haiku-5-5` through agentgateway |
| Go | `1.27.5`, `CGO_ENABLED=0` |

Every time and count below comes from one run, not a benchmark.

## L3.1 Multi-provider routing and failover

The primary group had a deliberately wrong OpenAI key. The Anthropic key was copied from the Secret `llm-secret` to `anthropic-secret` inside the cluster.

```
call 1: HTTP 401  Incorrect API key provided: sk-delib*********ron
call 2: HTTP 401
call 3: HTTP 401
call 4: HTTP 200  model=claude-haiku-5-5  pong
```

After the 60 s eviction the primary is tried again. Then **one** `401` was enough to evict it, not three.

For step 7 the lab's ModelConfig needed two changes ([copy](L3.1/gateway-llm.yaml)): the base URL ends in `/failover/v1`, and it names a virtual key. The Agent answered `pong`, and the gateway log shows the call on the failover route answered by Anthropic.

**Checkpoint**

1. Last failed call of the primary: 16:25:00, OpenAI, `401`. The fallback answered next, at 16:25:01, Anthropic. The first such pair was 16:23:50.
2. kagent holds no provider key, only a virtual key of the gateway. The model name `smart` is replaced by each provider's `model` in the backend. The alias file of part A was not run.
3. Anthropic answered, because three consecutive `401` answers evicted the OpenAI group for 60 s.
4. `gateway-llm` is `Accepted=True`.

**Part D.** With the filter `401`, four rows are from OpenAI: three before the eviction, which equals `consecutiveFailures`, and one after readmission. In the last hour Anthropic took 47,798 tokens and OpenAI none. The log is in the CloudNativePG cluster `agentgateway-pg`; the gateway gets its URI in the variable `REQUEST_LOG_DATABASE_URL`. **What is missing:** the page shows prompts and answers, and its proxy accepts any email domain (`--email-domain=*`); I saw no group or role restriction in its arguments. `alice` could read them. I did not try `bob` or `learner`.

## L3.2 A Go MCP server

The local test gave `401` without a token, three tools and `{"sum":5}`. I built the image once for `linux/arm64` and loaded it with `kind load`. Without a registry it has no repo digest in Docker. The node gives it a manifest digest on import, so I named the image `...@sha256:4b0d37b5...` inside the node ([Deployment](L3.2/10-deployment.yaml)). The pod ran from that reference. This digest exists only on this node.

The RemoteMCPServer discovered `echo get-sum purge-cache`. The Agent called `get-sum` and answered "2 + 3 = 5." Asked to purge, it said it has no such tool.

I did not run `build-push.sh` or `CLUSTER=1 ./test.sh`. The three cluster checks of the script were run one by one.

**Checkpoint**

1. Three layers: the server checks that the caller has the shared token; the AgentTemplate exposes only `echo` and `get-sum`; the gateway (L3.3) decides per call and per user.
2. `get remotemcpserver -o yaml` contains the token 0 times. The object only names the Secret `course-tools-auth`. The server's own copy is in `course-tools-token`, so the token lives in two Secrets, not one as the checkpoint says.
3. The image reference contains `@sha256:`.

## L3.3 Keycloak: authorization by claim

`alice` has `mcp-user` and `mcp-admin`, `bob` has `mcp-user`. The issuer is `http://keycloak.localhost:8080/realms/platform`, `aud` is `account`, the lifetime is 300 s.

| Caller | `tools/list` | `purge-cache` |
|---|---|---|
| no virtual key, or no token | `401` | `401` |
| `bob` | `echo`, `get-sum` | `{"code":-32602,"message":"unknown resource"}`, HTTP 400 |
| `alice` | `echo`, `get-sum`, `purge-cache` | `{"purged":"reports"}` |

The response for `bob` is the same as the recorded one.

**Step 5.** With `bob`'s token the server `course-tools-gw` discovered 2 tools and the Agent answered 42. **The gateway accepts an expired token for about 60 s:** `200` at 61 s after `exp`, `401` at 71 s. After that the Agent reports `tool 'get-sum' not found`, not an authentication error; the `401` is only in the egress log.

**Part 2.** Push 1 granted `bob` `mcp-admin` and added the throwaway user `carol`; a new token of `bob` listed three tools. Push 2 revoked the grant and removed `carol`. Both pushes went to the cluster's Gitea only.

| After push 2 | Roles in the token | `tools/list` |
|---|---|---|
| `bob`, token from before the push (32 s old) | `mcp-admin` | `echo`, `purge-cache` |
| `bob`, new token | `mcp-user` | `echo`, `get-sum` |

A revoked role works until the token expires.

- **Role taken by hand:** I removed `mcp-user` from `bob` with the Admin API, the call the console makes. Four minutes later it was still gone, the Job had not run again, and ArgoCD showed `Synced`. Push 2 restored it.
- **User removed from the list:** `carol` stayed in the realm, enabled, with `mcp-user`, and got a token. I then deleted her from Keycloak.

**What does "the realm follows Git" promise?** At each sync after a change, the roles of the users in the list become what Git says; it does not promise to notice a change made in Keycloak, to delete a removed user, or to end tokens already issued.

**Part 3.** The Platform has `oauth2-proxy.enabled: true`, but the controller is `auth.mode: insecure`, not `trusted-proxy`, and no `userIdClaim` is set. Unlike the lab text, the Platform already has two NetworkPolicies, for the controller and for the UI. `alice` signed in to the UI:

![Signed in as alice](screenshots/kagent-L3.3-sso-alice.png)

**Checkpoint.** An expired token stops the agent because the Secret holds a fixed string that nothing renews. With `actorJwt` the egress gateway attaches a token that Substrate issues for the Actor itself, as L3.6 step 5 shows.

The standalone variant of part 1 was not run.

## L3.4 Egress and sandboxes

A sandbox without a policy could not reach `pypi.org`. With the policy on the template a new one got `pypi status 200`, and a 22-byte file made the round trip. A reference to a missing policy gave `EgressPoliciesApplied=False`, `EgressPolicyNotFound`. The Agent `tools-demo-pypi` was Ready with its policy admitted; no request was made from it.

**The first sandbox, created before the policy, could reach PyPI too** after the template was changed. I repeated it with a new sandbox: blocked, then `200` after `kubectl apply`, same sandbox. The comment in the lab's file says existing sandboxes keep their revision. For egress grants, treat a template edit as affecting running sandboxes.

### Known gaps

Versions: chart `substrate` `1.0.1`, `ateworker-gvisor:v1.0.1`, egress gateway agentgateway `v1.7.0`.

**Probe 1, loopback.** The policy allowed one exact origin, `http://127.0.0.1.nip.io:15021`. A direct request never left the sandbox, because its DNS answered `127.0.0.1`. A request to a test address with `Host: 127.0.0.1.nip.io` reached the gateway, which refused it:

```
HTTP 503  backend not allowed
gateway log: error="dynamic backend resolved to a loopback or link-local address"
```

A name that the policy does not list got `403 actor egress policy denied`. **This does not match the expected result:** the gateway does filter, so for loopback the ADR-0013 rule is extra protection here, not the gap fix. The lecture sentence about the missing filter needs a correction for this version. The metadata address `169.254.169.254` and SNI were not tried.

**Probe 2, resume with a full pool.** A throwaway pool of one 2 CPU, 2 GiB worker holds one Actor of 1 CPU and 1 GiB ([files](L3.4/probe-pool.yaml)).

| Step | Result |
|---|---|
| second `create` | `Unavailable`, "Sandbox operation failed", in under 1 s; a record stays in `CREATING` |
| `resume` after another sandbox took the place | the same error; `SUSPENDED` with `RUNTIME_OPERATION_RESUME` |
| 60 s after the place was freed | no change |
| `resume` again | succeeded at once |

This matches the run of 2026-12-14. A resume that exceeds its time budget, and the status an A2A client gets, were not seen.

### Checkpoint

- The same probe failed, then succeeded. What changed: an `EgressPolicy` object and the template's reference to it.
- Three limits: no IPs, no paths, a wildcard is exactly one label. References are additive. These come from the lab's files; I did not test them.
- The namespace is the sharing boundary for policies and their credentials (documented, not tested).
- ADR-0013: no `*` in any EgressPolicy, and block `169.254.169.254/32`. The lab's reason is the missing post-resolution filter; probe 1 shows a filter for loopback in this version.
- **Not found:** the NetworkPolicy for `169.254.169.254/32`, neither in `course/platform` nor in the cluster.

### Go and Java

Go downloaded `golang.org/x/text` through `proxy.golang.org`. Java got `PKIX path building failed`. The sandbox sets `SSL_CERT_FILE`, `CURL_CA_BUNDLE` and similar variables to the egress gateway's trust bundle, but a JVM reads none of them. With the bundle imported into a temporary truststore the same program got `200`. The Java template needs that step.

## L3.5 A2A through the gateway

The HTTPRoute, backend and JWT policy already exist and belong to ArgoCD. `kubectl diff` shows no difference from the lab's file, so nothing was applied. curl got the Agent Card and a completed task. The Go client answered, continued the same Session, and streamed 9 events.

| Negative test | Result |
|---|---|
| no virtual key; no token; not a token; changed signature | `401` |
| expired token (1531 s after `exp`) | `401` |
| Go client with a wrong token | `401 Unauthorized` |
| a token with `aud: account`, issued to `platform-cli` | **`200`**: the policy has no `audiences` |
| `localhost:8083` from the host | no connection (`ClusterIP`) |
| the controller from a pod in `default` | no connection (NetworkPolicy) |
| the controller from a pod in `kagent`, no token | **`200`** |

A token for another client of the realm was not created, and a token of another issuer was not tried.

**Checkpoint**

- The client carries its own token, plus a virtual key that the gateway asks of every caller.
- Why the controller must not be exposed:

```mermaid
flowchart LR
  C[client] -->|token + virtual key| G[agentgateway: checks both] --> K[controller :8083, insecure]
  P[any pod in kagent] -->|no token, trusts X-User-Id| K
```

- The kagent CLI `1.0.2` has `--gateway-url` and `--user-id` and no flag for a bearer token.

## L3.6 Credential brokering

The workbench always sends `Authorization: Bearer placeholder` ([services](L3.6/00-services.yaml)).

| Step | Result |
|---|---|
| 1 host not in the policy | `Name or service not known` |
| 2 host only | `401`: the service got `placeholder` |
| 3 `secretKeyRef` | `200`, same sandbox |
| 4 missing Secret | `EgressPoliciesApplied=False`, `InvalidEgressPolicy`; the host no longer resolves |
| 5 `actorJwt` | `iss` `https://idp.ate-system.svc`, `sub` `actor/kagent/session-<id>`, `aud` `l36-echo`, 600 s |
| 6 suspend, resume | `200` |

In step 4 the first `exec` ended in `DeadlineExceeded`. A second try gave the expected DNS error. I did not look for the cause.

**Rotation.** With a new token in both Secrets the workbench got `401` up to 181 s and `200` from 196 s. The `publish` pod reads its token from an environment variable, so I also restarted it.

**Checkpoint**

- `401`: the destination is allowed and no credential is attached. `200` (the book's `201`): the credential was injected. A refused grant shows here as a host that does not resolve; the book's `403` for a grant does not occur with a Secret in the policy's own namespace.
- The Actor never held the token: the code it runs sends only `placeholder`, and the service accepts only the real value. The service here records no fingerprint.
- Keycloak JWT: Keycloak issues it, agentgateway checks it, the caller sends it. Actor JWT: Substrate's IdP issues it, the destination checks it, the egress gateway attaches it. The echo service only decoded it; it did not verify the signature.
- The policy belongs to the sandbox's template and Actor, not to the Worker, so suspend and resume keep it.
- Two limits, from the lab text: a grant covers a whole namespace and has no lifetime; resolved values are cached. The rotation delay above is within the five minutes that the lab text gives for the cache.

## L3.7 ADK workflow, part 1

`go vet` is clean, 9 of 9 tests pass, and `go run .` prints the three scenarios.

| Test | What it shows |
|---|---|
| `TestApprovedAdminPurges` | an admin with approval pauses once and the tool runs once |
| `TestGatewayDenialRoutesToFailureNode` | a denial takes the route `denied`; the tool does not run |
| `TestHumanRejectionStopsBeforeTheTool` | "reject" ends before the tool |
| `TestParkedWithoutAnAnswer` | without an answer the run stays paused and nothing runs |
| `TestSafeToolNeedsNoApproval` | `get-sum` needs no approval |
| `TestGuardTable` | the guard blocks an unapproved destructive tool and an unknown one |
| `TestBeforeToolGuardSkipsTheCall` | the callback skips the call although the server would allow it |
| `TestWithoutTheGuardTheGatewayIsTheAuthority` | without the guard an admin reaches the tool and a user is denied |
| `TestEndpointAuthPutsTheBearerTokenOnTheWire` | the provider's token arrives as `Authorization: Bearer` |

**Code questions**

1. **Where do URL and credential go?** `platformToolset` puts the URL in `mcptoolset.Config.Endpoint` and the credential in `Config.Auth`, a provider that returns a bearer token for each request. `connect` has neither: it uses an in-memory transport.
2. **What turns a tool error into a route?** `callTool` passes the error to `classify`, which returns `blocked`, `denied` (the text contains "denied"), `error` or `ok`, and the node emits it as the route. For HTTP 403 `classify` must match the status, and an error from `ts.Tools` must be routed too; now it fails the run. The real gateway of L3.3 answers differently again: it hides the tool from the list, so by reading the code `bob`'s purge would end in `report_error` ("tool not listed"), not `report_denied`. The workflow was not run against the gateway.
3. **Why does the test without the guard pass?** The fake gateway checks roles itself. The guard is a second check, not the authority.
4. **Why no side effect before `ResumeOrRequestInput`?** With `RerunOnResume` the node starts again from the top after the answer, so anything before the call would happen twice.

A denial must be a route so that the run can report it and end normally; `NewToolNode` in `v2.9.0` turns a tool error into a node error. The guard does not replace the gateway rule, because a changed or bypassed agent has no guard. Approval is not authorization: ADK does not check who approved.

## Problems and differences from the lab text

- **Newer pins.** The lab texts name kagent `1.0.1`, fork `v1.0.0`, Keycloak `26.8.2` and Langfuse. I followed the lock file.
- **The Mac slept during L3.3 part 2** (15:59:57 to 16:14:57). The first `task users -- apply` therefore "took" 1015 s, and the old-token test of push 1 was void. It was repeated at push 2. `caffeinate` ran afterwards.
- **My own mistake in probe 2:** the first pool lacked the labels `kagent.dev/worker-pool-name` and `-namespace`, so the template found no worker.
- **`sandbox-session.sh` was not run as a script;** it stops to ask for IDs. I typed its commands.
- **The Cleanup section of the labs README misses objects:** the Secrets of L3.2 to L3.4, the gateway objects of L3.1 and L3.3, `gateway-llm`, the step 5 and step 7 Agents, the namespace `l36` with its policy and template, and the Sessions.
- **Not checked:** traces in Phoenix, and anything with an OpenAI key.

## State after the labs

`alice` has `mcp-user` and `mcp-admin`, `bob` has `mcp-user`, `carol` is deleted. Gitea holds exactly the files of my checkout, and no file under `course/` differs. All 27 Applications are Synced and Healthy and `hello` is Ready. Objects, Secret names, namespaces, Actors and Sessions equal the state from before the labs. One stale image name stays in the node's CRI listing ([cleanup.txt](evidence/cleanup.txt)).
