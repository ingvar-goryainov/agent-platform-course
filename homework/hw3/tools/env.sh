export KUBECONFIG=$HOME/.kube/agent-platform-course.yaml
export PATH=$HOME/go/bin:$HOME/.local/bin:$PATH
export CGO_ENABLED=0
export REPO=${REPO:-$HOME/agent-platform-course}
export HW=$REPO/homework/hw3
export S=${S:-${TMPDIR:-/tmp}/hw3}; mkdir -p "$S"   # scratch files (sandbox and session IDs)
LABS=$REPO/course/Day3/labs
kc() { kubectl --context kind-platform "$@"; }
kag() { $REPO/course/platform/bootstrap/kagent-cli.sh "$@"; }
[ "$(kubectl config current-context)" = kind-platform ] || { echo "WRONG CONTEXT" >&2; exit 1; }
# mask JWTs, home path, email
mask() { sed -E -e 's/eyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_.-]+/<jwt>/g' -e "s#$HOME#~#g" -e 's/[A-Za-z0-9._%+-]+@gmail\.com/<email>/g'; }
# ev FILE 'command'  : append date, command, output, exit code
ev() { local f="$HW/evidence/$1" c="$2" rc; { echo "\$ $c"; ( eval "$c" ) 2>&1; rc=$?; [ $rc = 0 ] || echo "exit code: $rc"; echo; } | mask | tee -a "$f"; }
note() { local f="$HW/evidence/$1"; shift; printf '%s\n\n' "$*" | mask | tee -a "$f"; }
start() { { date '+%Y-%m-%d %H:%M:%S %Z'; echo "$2"; echo; } >> "$HW/evidence/$1"; }
