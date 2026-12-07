# Zephyr Notecard Power Management

Only start this after the application is confirmed working. The Notecard-side patterns (power gating vs. deep sleep with ATTN wake, sync intervals, `card.attn` sleep) are described in the shared section below; this section covers the Zephyr side.

## Let the Kernel Idle

The biggest host-side saving on Zephyr comes from letting the kernel idle. Never busy-wait: block in `k_sleep()`, `k_sem_take()`, or `k_msgq_get()` between readings, so the idle thread runs. With `CONFIG_PM=y`, Zephyr's power management subsystem can then enter the SoC's low-power states while every thread is blocked. Which states exist, and what else they need (for example a low-power timer as the system clock so the kernel can wake on time), depends on the SoC and board, so check the Zephyr power management documentation and the board's documentation before enabling it.

For production:

- quiet or disable note-c's log (`NoteSetLogLevel(NOTE_C_LOG_LEVEL_WARN)` or `CONFIG_BLUES_NOTECARD_LOGGING=n`), and consider `CONFIG_LOG=n`; console output costs power.
- use the voltage-variable `voutbound`/`vinbound` sync intervals on battery power (see `connectivity`).

## Power Gating (Notecarrier F)

With power gating, the Notecard cuts the host's power for the whole sleep period, and the host cold-boots on wake, so `main()` runs from the top every time. Use note-c's `NotePayload` helpers, shown in the shared section below, to save state before sleeping and restore it in `main()`. Save a `configured` flag with that state, and call `notecard_configure()` on each wake until it succeeds, rather than looping in `main()`.

`NotePayloadSaveAndSleep()` only returns if `ATTN` isn't switching the host's power. On a Notecarrier F, the `FEATHER_EN` switch on the back must be set to `N_ATTN`. After it returns, log the problem and `k_sleep()` for the sleep period instead, so the application keeps working.

## Deep Sleep With ATTN Wake (Notecarrier CX, Shared Power Rail)

When the host shares a power rail with the Notecard, the host stays powered and the Notecard wakes it with a rising edge on `ATTN`. On Zephyr, the simplest form reuses the `ATTN` interrupt setup from `connectivity` (`attn`, `attn_sem`, and `attn_setup()`): send `card.attn` `sleep`, confirm `ATTN` went `LOW`, then block on the semaphore the `ATTN` interrupt gives. While the application is blocked, the kernel idles, and with `CONFIG_PM=y` the SoC can enter a low-power state from which the GPIO interrupt wakes it.

Don't also run `notecard_attn_loop()` from `connectivity`. Two threads waiting on `attn_sem` take each other's wakes. To act on inbound Notes, use `sleep,files` and call `drainInbound()` after every wake instead (see Inbound Notes on a Sleeping Device below).

```c
// In src/notecard.c: attn, attn_sem, and attn_setup() as in the connectivity
// document (call attn_setup() once at startup); requestSleep() as in the
// shared section below.
static void sleep_until_attn(uint32_t seconds)
{
    k_sem_reset(&attn_sem);
    if (!requestSleep(seconds)) {
        return; // try again on the next pass
    }

    // Don't sleep until ATTN has gone LOW. If it never does, ATTN isn't
    // reaching the host, and nothing would wake it.
    int64_t deadline = k_uptime_get() + 5000;
    while (gpio_pin_get_dt(&attn) == 1 && k_uptime_get() < deadline) {
        k_sleep(K_MSEC(10));
    }
    if (gpio_pin_get_dt(&attn) == 1) {
        LOG_ERR("ATTN did not go low; check the ATTN wiring");
        return;
    }

    // Block until the ATTN rising edge, with a backstop slightly longer than
    // the requested sleep.
    k_sem_take(&attn_sem, K_SECONDS(seconds + 60));
}
```

Deeper SoC-specific modes (for example STM32 STOP2, or a full `sys_poweroff()` that ends in a reset) need the `ATTN` GPIO configured as a wake-up source for that mode. Support varies by SoC; check the Zephyr and board documentation, and use `docs_search` for Blues guidance on low-power host design.
