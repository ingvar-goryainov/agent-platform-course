#!/usr/bin/env bash
. "$(dirname "$0")/env.sh"
pod=$(kc get pod -n gitea -l app=gitea -o jsonpath='{.items[0].metadata.name}')
cd $REPO/course/platform
diff <(kc exec -n gitea $pod -- git -c safe.directory='*' -C /var/lib/gitea/git/repositories/platform/platform.git ls-tree -r main | awk '{print $3"  "$4}' | sort -k2) \
     <(git ls-files . | while read f; do echo "$(git hash-object "$f")  $f"; done | sort -k2) && echo "Gitea holds exactly the $(git ls-files . | wc -l | tr -d ' ') files of the checkout"
