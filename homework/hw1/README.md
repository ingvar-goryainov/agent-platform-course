# Homework 1: the Platform and a first agent

All Day 1 labs, L1.0 to L1.6, run on 23 December 2026. The Production install is up, the Day 1 install test finished with **70 PASS, 0 FAIL, 0 SKIP**, and the agent `hello` answers through agentgateway.

## Results

| Lab | Checkpoint | Result | Evidence |
|---|---|---|---|
| L1.0 Tools | Every tool at its pinned version, exit code 0 | **Partly met:** all tools match the lock file, but the script exits 1 ([why](#l10-tools)) | [before](evidence/L1.0-before.txt), [after](evidence/L1.0-after.txt) |
| L1.1 Production install | Every Application Synced and Healthy, or the install test with no `FAIL` | Met, both ways | [bootstrap](evidence/L1.1-bootstrap.txt), [waves](evidence/L1.1-waves.txt), [checks](evidence/L1.1-verify.txt), [Git change](evidence/L1.1-gitops-change.txt), [install test](evidence/L1.1-install-test.txt) |
| L1.2 Simple install | Pods Running, one ready worker, three Harnesses, no Platform namespaces | Met | [output](evidence/L1.2-simple-install.txt) |
| L1.3 agentgateway | Two `401` without a key, an answer with the virtual key | Met | [output](evidence/L1.3-agentgateway.txt) |
| L1.4 Hello agent | The agent answers; its trace has the gateway's model call | Met, in Phoenix instead of Langfuse | [chat](evidence/L1.4-hello-agent.txt), [trace](evidence/L1.4-trace.txt) |
| L1.5 Suspend and resume | A three-line note | Met | [output](evidence/L1.5-suspend-resume.txt) |
| L1.6 ADK Go (optional) | The console answers from `describe_cluster`, no provider key exported | Met | [output](evidence/L1.6-adk-go.txt) |

## Environment

| | |
|---|---|
| Machine | macOS arm64, 8 CPUs, 16 GiB; Docker has 12 GiB |
| Course version | commit `1baa893` |
| Cluster | kind `v0.33.0`, node `v1.37.0`, kubectl `v1.37.4` |
| Platform | ArgoCD `v3.6.7`, kagent `1.0.2`, Substrate `1.0.1`, agentgateway `v1.8.1` |
| Model | Anthropic `claude-haiku-5-5`; the Simple install chose `claude-haiku-4-5` |
| Trace store | Phoenix, the Platform's default |

## L1.0 Tools

All required tools are installed. `check-tools.sh` still prints one `WRONG VERSION` line and exits 1:

```
kagent      ok   {"build_date":"2026-12-11","git_commit":"f718be2","kagent_version":"1.0.2"}
kagent      WRONG VERSION: the Platform needs the 1.0.1 CLI ...
```

The script has `1.0.1` written into it, while `platform-lock.json` pins `1.0.2` and `install-kagent-cli.sh` installs that. I followed the lock file, because the Platform itself runs `1.0.2`.

## L1.1 Production install

```bash
cd course/platform && ./bootstrap/bootstrap.sh
```

- **Sync:** 26 Applications and the root `platform` became Synced and Healthy 13 minutes after the start. That includes a second bootstrap run: the first had no provider key yet, and the second added it.
- **Checks:** 3 CA pools for pod certificates, 4 PostgreSQL Clusters in a healthy state, the WorkerPool with one ready worker, both Gateways `PROGRAMMED True`.
- **Sign-in:** the single user `learner` opens ArgoCD, the kagent UI and the agentgateway UI through Keycloak.
- **Change through Git:** I added the label `course/lab: day1` to the namespace `kagent` and pushed to Gitea. ArgoCD applied it, and removed it again after I reverted the line. I asked ArgoCD for a refresh instead of waiting up to three minutes.

```
kagent   Active   11m   ate.dev/api-access=true,course/lab=day1,kubernetes.io/metadata.name=kagent
kagent   Active   13m   ate.dev/api-access=true,kubernetes.io/metadata.name=kagent
```

Install test, `CLUSTER=platform REUSE=1 ./test-day1-install.sh`:

```
PASS 70  FAIL 0  SKIP 0  WARN 0
```

![ArgoCD: 27 Applications Healthy and Synced](screenshots/argocd-applications.png)

## L1.2 Simple install

`kagent install` on its own cluster, `simple`. The hello agent, chat and observer also worked there. I deleted the cluster afterwards.

- **What it gives:** kagent, Agent Substrate, one bundled PostgreSQL pod, one worker, three Harnesses.
- **What it leaves out:** ArgoCD, CloudNativePG, Keycloak, agentgateway and a trace store. Model calls go straight to the provider, so the provider key sits in the namespace `kagent`.

## L1.3 agentgateway

```
1. models, no key:        HTTP 401   (expect 401)
2. MCP, no key:           HTTP 401   (expect 401)
3. models, virtual key:   18 model names
4. chat, virtual key, model claude-haiku-5-5:
Hello there, friend! How are you?
...
```

The provider key is only in `agentgateway-system`. `default-model-config` has the gateway as `baseUrl` and names the Secret `agentgateway-virtual-keys`, so agents using it hold a key that opens only the gateway.

![agentgateway UI, signed in through Keycloak](screenshots/agentgateway-ui.png)

## L1.4 Hello agent

`hello` was Ready within 22 seconds. Session `01a2a4cb-5b7f-795a-83de-a27ec16a647e` ran as the Actor `session-<SESSION_ID>` from the template `kagent/hello-8afa32dde3bc`. I also chatted with it in the kagent UI:

![Chat with hello in the kagent UI](screenshots/kagent-hello-chat.png)

Each chat turn is one trace. This is the second turn, shortened:

```
a2a.request
  invoke_agent hello
    generate_content claude-haiku-5-5
      HTTP POST
POST /v1/chat/completions    gateway=agentgateway-system/agentgateway-proxy status=200
  POST api.anthropic.com:443
```

The model call went through the gateway, and only the gateway called Anthropic.

![The same trace in Phoenix](screenshots/phoenix-trace.png)

## L1.5 Suspend and resume

```
22:40:30  ACTOR_STATE_SUSPENDED worker: <none>
22:40:33  ACTOR_STATE_RUNNING worker: kagent/kagent-default-7965d96fb5-thzdn
22:40:36  ACTOR_STATE_SUSPENDED worker: <none>
```

1. **Observer:** the Actor was on a worker for one line per turn, and `SUSPENDED` with no worker between turns.
2. **Turn after the one-minute pause:** 3.2 seconds, including the resume and the CLI's port-forward. The answer was still "pelican".
3. **What survives:** the conversation does. Process memory does not.

**Which part came from PostgreSQL, and what would a Go variable lose?** The word "pelican" came from the conversation history in `kagent-pg`; the model only wrote the sentence around it. If the agent had kept the word only in a Go variable, it would be lost at the suspend when the turn ended.

## L1.6 ADK Go

```
User -> Tell me about the cluster named kagent
Agent -> The cluster "kagent" has 1 control-plane node, runs on kind, and uses gVisor workers.
```

The facts come from the tool `describe_cluster`. The process had the gateway's virtual key and no provider key.

**What the `Agent` object adds:** a stored Session with history, a snapshot to resume from, a gVisor sandbox, and a trace linked to the Session.

## Problems and differences from the lab text

- **Two clusters at once overloaded the machine.** While the Simple install ran beside the Platform, the load average passed 140. Health checks timed out and Platform pods restarted, including `kagent-controller`. I paused the Platform's node container, finished L1.2, deleted `simple` and resumed the Platform. Every pod and Application recovered without a repair, and the install test and the L1.5 timings were run after that.
- **Phoenix instead of Langfuse.** L1.4 describes Langfuse, but the Platform now installs Phoenix by default. The trace shows the same thing.
- **One more Application than the lab lists.** An Anthropic key also turns on the Claude Harness, which adds the Application `harnesses`.
