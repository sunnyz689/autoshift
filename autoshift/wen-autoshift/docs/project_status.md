# Project Status

## Summary

`wen-autoshift` is in pilot-mature state for the `wen` machine:

- Time-based mode switch (`work` / `offwork`) is implemented.
- Config-driven app start/stop orchestration is implemented.
- Windows tray background runtime is implemented.
- Local control panel API and tray-opened wizard are implemented.
- Manual correction mode is implemented for per-app start/stop and daily history tracking.
- User-activity aware transition prompt is implemented.
- Mode-switch prompting is now unconditional on transitions, with a 60-second auto-continue timeout.
- Admin and non-admin mixed launch behavior is implemented.
- Start actions now use a two-step launch fallback: normal launch first, then an elevated retry if the app is rejected or does not become visible within 10 seconds.

## Runtime behavior

1. Agent loads profile config and computes desired mode from schedule.
2. On transition, it checks activity and may prompt user.
3. It executes configured actions in order.
4. During steady periodic ticks, it performs health checks for `start` actions with `start_policy=keep_running` only.
5. `stop` / `save_stop` actions execute only on mode transition or explicit manual check (`立即检查一次` from tray or `POST /api/tick`).
6. Automatic stop/save_stop skips processes that were not auto-started today or were manually claimed, to avoid killing user-started instances.
7. Tray panel can read/save the live config file and trigger immediate reload+tick.

## Current constraints

1. Some third-party app families may require elevated context to stop reliably.
2. `save_stop` is currently extension-oriented and not full UI-automation save logic.
3. Real production rollout to other machines is not yet completed.
4. Control panel currently uses localhost-only HTTP and does not include authentication (single-user desktop assumption).
5. Manual start is only available for apps with a configured start path.

## Artifacts

- Runtime config: `tools/config.json`
- Control panel entry: tray menu `打开状态面板`
- Manual correction entry: `http://127.0.0.1:2407/`
- Tray-only executable: `release/AutoShift.exe`
- Logs: `tools/autoshift.log`
- Test reports: `tools/reports/*.log`
