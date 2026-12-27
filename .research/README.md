# 明天同一时间，提醒该响几次？

用户选了“明天同一时间”。在纽约，凌晨的某个时间可能不存在，也可能出现两次。一次性提醒需要先确定是哪一个瞬间，再交给调度器。

## 日期算对了，时间仍可能有两个答案

[`DateTime.AddPeriod(Days(1))`](../datetime.go) 先移动日期，把原来的钟点放回同一时区，再求出所有匹配的瞬间。调用本身成功，只说明日历运算完成。接下来检查 [`LocalResolution`](../local_datetime.go)。

| 纽约当地起点 | 次日同一钟点 | 提醒界面的选择 |
| --- | --- | --- |
| 2026-03-07 02:30 | 3 月 8 日不存在这个钟点 | 保留原输入，提示另选时间 |
| 2026-10-31 01:30 | 11 月 1 日有两个 01:30 | 按时间先后列出，显示各自的 UTC 偏移 |
| 2026-03-07 12:00 | 3 月 8 日只有一个中午 | 直接用 `Only()` 取得结果 |

[日历运算测试](../datetime_test.go)覆盖前两行。[本地时间测试](../local_datetime_test.go)进一步验证两种错误。`Only()` 遇到缺失返回 `ErrNonexistentTime`，遇到重复返回 `ErrDuplicateTime`。若业务已约定取第一次或最后一次，可用 `Earliest()` 或 `Latest()`。两者遇到缺失都会报错。

第三行若改用 `Add(24 * Hour)` 会到下午一点。[入门示例](../README.md#keep-the-same-local-time-tomorrow)适合用来区分“明天”和“24 小时后”。

## 迁移时，保留用户的选择

[Moment Timezone 的 `Zone.parse`](../.references/moment-timezone/moment-timezone.js) 受两个全局开关影响，默认将不存在的时间顺延，重复时偏向较早的一次。[Pendulum 的 `Timezone.convert`](../.references/pendulum/src/pendulum/tz/timezone.py) 对没有时区的输入会依据 `fold` 调整，也可要求两种情况都抛错。

在本库，调用方可以先看 [`Candidates()`](../SPECS/50-timezone.md#dst-resolution) 再决定。重复时保存选中的 `Instant()` 和时区标识，只存日期与钟点会让下次打开时再次面对同一选择。缺失时不要固定加一小时，测试中还有整天被跳过的例子。

[可运行的提醒示例](../example_test.go)展示如何按偏移量区分两次 01:30，保存用户选中的瞬间，并在原时区重新显示。运行 `go test -run '^ExampleDateTime_AddPeriod_reminder$' .` 可同时验证重复和缺失的钟点。
