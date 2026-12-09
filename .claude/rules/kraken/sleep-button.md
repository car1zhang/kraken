---
paths:
  - "internal/core/sleep*.go"
  - "internal/api/sleep*.go"
  - "web/_ui/src/components/chrome/SleepControl*"
---

# The sleep button

The header's `☾ SLEEPABLE` / `☀ ALWAYS ON` button (`web/_ui/src/components/chrome/SleepControl.tsx`, `GET/POST /api/sleep` in `internal/api/sleep.go`, the primitive in `internal/core/sleep.go`) is the board's form of a `togglesleep` shell function: disabling sleep runs `sudo -n /usr/bin/pmset -a disablesleep 1` and starts a `caffeinate -d -i -s -u` in its own session unless one already runs, enabling writes `0` and `pkill`s every caffeinate whose full command line is exactly `caffeinate -d -i -s -u` (by name or path, `caffeinatePattern`), which leaves caffeinates started with other flags alone. A failure after the pmset write landed (the caffeinate would not start, or could not be ended) is still an error, worded to say which state the machine is now in. The state is never stored: every GET reads `pmset -g`'s `SleepDisabled` row, so a toggle made in a terminal and one made on the board read and undo each other, and the POST carries the state wanted (`{"disabled": bool}`, the key required) and answers with the read-back. `sudo -n` never prompts, so a machine with no passwordless sudoers rule for `/usr/bin/pmset` gets a 409 naming the rule, which the button toasts. The button polls the route every 10s on its own, apart from the board payload, renders nothing until the route has answered, and the route sits at the default paired tier with its POST mirror-gated inline.
