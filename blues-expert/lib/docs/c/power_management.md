# C (note-c) Notecard Power Management

Only start this after the application is confirmed working. The Notecard-side patterns (power gating vs. deep sleep with ATTN wake, sync intervals, `card.attn` sleep) are described in the shared section below; this section covers the host side with the STM32 HAL.

For production:

- quiet note-c's log with `NoteSetLogLevel(NOTE_C_LOG_LEVEL_WARN)` (see `debugging`); console output costs power.
- use the voltage-variable `voutbound`/`vinbound` sync intervals on battery power (see `connectivity`).

## Deep Sleep With ATTN Wake (Notecarrier CX, Shared Power Rail)

When the host shares a power rail with the Notecard, as the Notecarrier CX's STM32L433 does, the host stays powered and the Notecard wakes it with a rising edge on `ATTN`. On STM32L4, the deepest mode that keeps RAM and wakes on a GPIO interrupt is STOP2, which draws a few µA. The application resumes where it stopped, so `main()` keeps its familiar shape: read, add a Note, sleep.

Configure the `ATTN` GPIO as in `connectivity` (a rising-edge EXTI pin labelled `ATTN`, with its NVIC interrupt enabled). On a CX, jumper `ATTN` to a free GPIO such as `D5` (`PB8`). NEVER connect `ATTN` to `EN` on a CX (see below). Don't also run `notecard_attn_poll()` from `connectivity`: the sleep loop is the only `ATTN` user. To act on inbound Notes, use `sleep,files` and call `drainInbound()` after every wake instead (see Inbound Notes on a Sleeping Device below).

In `notecard.c`, add `requestSleep()` from the shared section below, and a public wrapper for `main.c`, declared in `notecard.h` as `bool notecard_request_sleep(uint32_t seconds);`:

```c
// Ask the Notecard to raise ATTN after `seconds`. Returns false if the
// Notecard didn't accept the request.
bool notecard_request_sleep(uint32_t seconds)
{
    return requestSleep(seconds);
}
```

In `main.c`:

```c
/* USER CODE BEGIN PFP */
static void sleep_until_attn(uint32_t seconds);
/* USER CODE END PFP */

  // ... in main(), replace HAL_Delay(SAMPLE_INTERVAL_MS) at the end of the
  // loop with:
    sleep_until_attn(SAMPLE_INTERVAL_MS / 1000);

/* USER CODE BEGIN 4 */
// Sleep in STOP2 until the Notecard raises ATTN, `seconds` from now. If the
// Notecard can't be asked, or ATTN doesn't go LOW, wait with HAL_Delay()
// instead, so the application keeps its cadence.
static void sleep_until_attn(uint32_t seconds)
{
  if (!notecard_request_sleep(seconds)) {
    NoteDebugf("sleep request failed\r\n");
    HAL_Delay(seconds * 1000);
    return;
  }

  // Don't sleep until ATTN has gone LOW. If it never does, ATTN isn't
  // reaching the host, and nothing would wake it.
  uint32_t start = HAL_GetTick();
  while (HAL_GPIO_ReadPin(ATTN_GPIO_Port, ATTN_Pin) == GPIO_PIN_SET &&
         HAL_GetTick() - start < 5000) {
    HAL_Delay(10);
  }
  if (HAL_GPIO_ReadPin(ATTN_GPIO_Port, ATTN_Pin) == GPIO_PIN_SET) {
    NoteDebugf("ATTN did not go low; check the ATTN wiring\r\n");
    HAL_Delay(seconds * 1000);
    return;
  }

  HAL_SuspendTick();
  // With interrupts masked, an ATTN edge after this check still ends the
  // WFI, so the host can't sleep through a wake that has already happened.
  __disable_irq();
  if (HAL_GPIO_ReadPin(ATTN_GPIO_Port, ATTN_Pin) == GPIO_PIN_RESET) {
    HAL_PWREx_EnterSTOP2Mode(PWR_STOPENTRY_WFI);
  }
  __enable_irq();

  // STOP2 stops the PLL, and the core wakes on the MSI clock. Restore the
  // system clock before anything that depends on it, such as the UART.
  SystemClock_Config();
  HAL_ResumeTick();
}
/* USER CODE END 4 */
```

Notes:

- `HAL_GetTick()`, and so note-c's millisecond counter, doesn't advance during STOP2.
- `HAL_UART_Transmit()` returns only once the last byte has been sent, so debug output isn't cut off by the sleep.
- While the host is in STOP2, the debugger can't connect to it normally. `STM32_Programmer_CLI -c port=SWD mode=UR` (the flash command in `firmware_entrypoint`) connects under reset, so it still works. Calling `HAL_DBGMCU_EnableDBGStopMode()` keeps the debugger connected during STOP2, at the cost of a much higher sleep current, so use it only while debugging.
- If `ATTN` never rises (for example if the Notecard loses power), the host sleeps until reset. For a backstop, also wake on the RTC's wakeup timer, set slightly longer than the requested sleep; configure the RTC in CubeMX first.

For other MCUs, the shape is the same: request the sleep, confirm `ATTN` went `LOW`, enter the deepest low-power mode that keeps RAM and wakes on a GPIO interrupt, and restore the clocks after waking.

## Power Gating (Notecarrier F)

With power gating, the Notecard cuts the host's power for the whole sleep period, and the host cold-boots on wake, so `main()` runs from the top every time. Use note-c's `NotePayload` helpers, shown in the shared section below, to save state before sleeping and restore it in `main()`. Save a `configured` flag with that state, and call `notecard_configure()` on each wake until it succeeds, rather than looping in `main()`.

`NotePayloadSaveAndSleep()` only returns if `ATTN` isn't switching the host's power. On a Notecarrier F, the `FEATHER_EN` switch on the back must be set to `N_ATTN`. After it returns, log the problem and `HAL_Delay()` for the sleep period instead, so the application keeps working.
