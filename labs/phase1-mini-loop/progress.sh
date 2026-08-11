#!/usr/bin/env bash
# 逐个运行测试函数并汇总进度。
#
# 为什么需要它：未实现的桩函数会 panic，而 panic 会中止整个测试二进制，
# 导致 `go test ./...` 一次只能看到一个失败。逐函数运行才能看到全局进度。
#
# 两个坑（都踩过了）：
#   1. 不要用 GROUPS 当变量名 —— 它是 bash 内置只读数组（当前用户的组 ID），
#      赋值会被静默忽略。
#   2. `go test -run '^NoSuchTest$'` 在匹配不到任何测试时**退出 0**，
#      光看退出码会得到假绿。必须校验真的跑了这个测试。

set -uo pipefail
cd "$(dirname "$0")"

PKG="./runtime"

# 按建议的实现顺序分组。格式："标签|测试名 测试名 ..."
declare -a TEST_GROUPS=(
  "step1 状态迁移|TestTransition_Exhaustive TestTransition_TerminalIsAbsorbing TestTransition_AnyNonTerminalCanFail TestTransitionTo_BumpsVersion TestTransitionTo_RejectsIllegal TestTerminate_Idempotent"
  "step1 错误分类|TestAsRuntimeError_PassesThrough TestAsRuntimeError_Nil TestAsRuntimeError_Wrapped TestAsRuntimeError_Classification TestNewModelOutputError"
  "step2 退避重试|TestBackoff_ExponentialNoJitter TestBackoff_CapsAtMaxDelay TestBackoff_JitterWithinRange TestPolicyFor TestRuntimeError_RetryableMatrix"
  "step2 停滞检测|TestIsStuck_EmptyHistory TestIsStuck_RepeatedIdenticalCall TestIsStuck_BelowRepeatLimit TestIsStuck_DifferentArgsNotStuck TestIsStuck_OutsideWindow TestIsStuck_NoProgress TestIsStuck_ProgressResets"
  "step2 工具执行与幂等|TestExecute_Success TestExecute_UnknownToolFedBack TestExecute_ToolErrorBecomesObservation TestExecute_IdempotentOnReplay TestExecute_WritesPendingBeforeInvoke TestExecute_TruncatesLargeOutput TestExecute_RespectsTimeout"
  "step2 核心循环|TestLoop_HappyPath TestLoop_StepLimit TestLoop_ToolFailureFedBack TestLoop_PoisonLoop TestLoop_ContextCancelled TestLoop_TokenLimit TestLoop_CheckpointEveryStep"
  "step4 崩溃恢复|TestResume_NoDoubleExecution TestResume_TerminalNotResumable TestResume_NotFound TestRecoveryDecision TestResume_SideEffectToolRequiresHuman"
)

GREEN=$'\033[32m'; RED=$'\033[31m'; YELLOW=$'\033[33m'
DIM=$'\033[2m'; BOLD=$'\033[1m'; RESET=$'\033[0m'

# run_one 返回 0=通过, 1=失败, 2=测试不存在（拼写错误/被删）
run_one() {
  local name="$1" out
  out="$(go test "$PKG" -run "^${name}\$" -count=1 -v 2>&1)"
  if printf '%s' "$out" | grep -q "no tests to run"; then
    return 2
  fi
  if printf '%s' "$out" | grep -q -- "--- PASS: ${name}"; then
    return 0
  fi
  return 1
}

total=0; passed=0; missing=0
echo
echo "${BOLD}Phase 1 Lab 进度${RESET}"
echo

for entry in "${TEST_GROUPS[@]}"; do
  label="${entry%%|*}"
  tests="${entry#*|}"
  gtotal=0; gpassed=0
  declare -a bad=()

  for tn in $tests; do
    gtotal=$((gtotal + 1)); total=$((total + 1))
    run_one "$tn"
    case $? in
      0) gpassed=$((gpassed + 1)); passed=$((passed + 1)) ;;
      2) missing=$((missing + 1)); bad+=("$tn ${YELLOW}(测试不存在)${RESET}") ;;
      *) bad+=("$tn") ;;
    esac
  done

  if [ "$gpassed" -eq "$gtotal" ]; then
    printf '  %s✔%s %-24s %s%d/%d%s\n' "$GREEN" "$RESET" "$label" "$GREEN" "$gpassed" "$gtotal" "$RESET"
  else
    printf '  %s✘%s %-24s %s%d/%d%s\n' "$RED" "$RESET" "$label" "$RED" "$gpassed" "$gtotal" "$RESET"
    for f in "${bad[@]}"; do
      printf '      %s· %s%s\n' "$DIM" "$f" "$RESET"
    done
  fi
done

echo
pct=0
[ "$total" -gt 0 ] && pct=$(( passed * 100 / total ))
bar_len=24
filled=$(( pct * bar_len / 100 ))
bar=""
for ((i = 0; i < bar_len; i++)); do
  if [ "$i" -lt "$filled" ]; then bar+="█"; else bar+="░"; fi
done

color="$RED"
[ "$passed" -eq "$total" ] && color="$GREEN"
printf '  %s%s%s  %s%d/%d (%d%%)%s\n' "$color" "$bar" "$RESET" "$BOLD" "$passed" "$total" "$pct" "$RESET"

if [ "$missing" -gt 0 ]; then
  echo
  echo "  ${YELLOW}注意：有 ${missing} 个测试名在代码里找不到，检查 progress.sh 的清单是否过期。${RESET}"
fi

echo
if [ "$passed" -eq "$total" ]; then
  echo "  ${GREEN}${BOLD}全绿。跑 make test-race 确认无竞态，然后回 05-lab 文档做 step3。${RESET}"
else
  echo "  ${DIM}下一步：从最上面那个 ✘ 分组开始。单独调试用：${RESET}"
  echo "  ${DIM}  go test ./runtime -run '^TestName\$' -v${RESET}"
fi
echo
