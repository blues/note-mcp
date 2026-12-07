# C (note-c) Notecard Connectivity

The Notecard-side guidance below is shared with the other note-c based SDKs. With note-c directly:

- `PRODUCT_UID` in the examples is the `#define` in `notecard.c` (see `best_practices`).
- Retry startup configuration from `main()` until it succeeds, as the `main.c` in `best_practices` does.

## ATTN Interrupts With the STM32 HAL

Wire the Notecard's `ATTN` pin to a free GPIO on the host, and configure that pin in CubeMX:

- Set the pin to `GPIO_EXTIn`, and give it the user label `ATTN`, so CubeMX generates `ATTN_Pin` in `main.h`.
- In its GPIO settings, set the mode to external interrupt with rising edge trigger detection, and no pull-up or pull-down: the Notecard drives `ATTN` push-pull.
- In the NVIC settings, enable the pin's EXTI interrupt (for example "EXTI line[9:5] interrupts" for pins 5 to 9).

On a Notecarrier CX, `ATTN` isn't connected to the host. Jumper the CX's `ATTN` pin to a free GPIO on the same header, such as `D5`, which is `PB8` on the host.

CubeMX then generates the interrupt handler, which calls the HAL's `HAL_GPIO_EXTI_Callback()`. Define that callback in `main.c`, and have it do nothing but record the event. A loop then sends the Notecard requests (`armAttn()`, `rearmAttn()`, and `handleAttn()` from the [Interrupt-Driven Inbound](#interrupt-driven-inbound-with-the-attn-pin) section below). NEVER send Notecard requests from the callback: it runs in interrupt context.

Add this code, and the shared helpers it calls, to `notecard.c`, which already includes `note.h` (see `best_practices`). The helpers are `static`, so they must be in the same file. It uses only note-c, including note-c's millisecond timer, `NoteGetMs()`. Declare the three functions in `notecard.h`:

```c
void notecard_attn_signal(void);
void notecard_attn_init(void);
void notecard_attn_poll(void);
```

```c
#define ATTN_CHECK_INTERVAL_MS (10 * 60 * 1000) // check anyway every 10 minutes
#define ATTN_RETRY_MS 5000

static volatile bool attnFired;
static uint32_t nextAttnCheckMs;

// Called from HAL_GPIO_EXTI_Callback() in interrupt context: only record
// the event.
void notecard_attn_signal(void)
{
    attnFired = true;
}

// Call once from main(), after notecard_configure() succeeds.
void notecard_attn_init(void)
{
    while (!armAttn()) {
        NoteDebugf("ATTN not armed, retrying\r\n");
        NoteDelayMs(1000);
    }
    // Read any Notes that arrived before the arm on the first poll.
    attnFired = true;
}

// Call from the main loop. Handles ATTN when it fired, or when the next
// check is due.
void notecard_attn_poll(void)
{
    if (!attnFired && (int32_t)(NoteGetMs() - nextAttnCheckMs) < 0) {
        return;
    }
    // Clear the flag first, so an ATTN during handleAttn() isn't lost.
    attnFired = false;

    // handleAttn() re-arms with rearmAttn(), then drains the inbound
    // Notefile. If re-arming failed, ATTN can't fire, so retry soon.
    uint32_t wait = ATTN_CHECK_INTERVAL_MS;
    if (!handleAttn()) {
        NoteDebugf("ATTN not re-armed, retrying\r\n");
        wait = ATTN_RETRY_MS;
    }
    nextAttnCheckMs = NoteGetMs() + wait;
}
```

In `main.c`, arm `ATTN` after configuring the Notecard, and replace the main loop's long `HAL_Delay()` with a check of the time, so the loop also polls for `ATTN`:

```c
/* USER CODE BEGIN 2 */
  notecard_platform_init(&hi2c1, &hlpuart1);

  while (!notecard_configure()) {
    NoteDebugf("Notecard not configured, retrying\r\n");
    HAL_Delay(1000);
  }
  notecard_attn_init();

  uint32_t lastSampleMs = HAL_GetTick() - SAMPLE_INTERVAL_MS; // sample now
  /* USER CODE END 2 */

  /* Infinite loop */
  /* USER CODE BEGIN WHILE */
  while (1)
  {
    /* USER CODE END WHILE */

    /* USER CODE BEGIN 3 */
    if (HAL_GetTick() - lastSampleMs >= SAMPLE_INTERVAL_MS) {
      lastSampleMs = HAL_GetTick();

      double celsius, volts;
      bool haveTemp = notecard_read_temperature(&celsius);
      bool haveVolts = notecard_read_voltage(&volts);
      if (!notecard_add_reading(haveTemp ? &celsius : NULL,
                                haveVolts ? &volts : NULL)) {
        NoteDebugf("note.add failed\r\n");
      }
    }

    notecard_attn_poll();
  }
  /* USER CODE END 3 */
}

/* USER CODE BEGIN 4 */
// The HAL calls this from the EXTI interrupt handler CubeMX generated.
void HAL_GPIO_EXTI_Callback(uint16_t GPIO_Pin)
{
  if (GPIO_Pin == ATTN_Pin) {
    notecard_attn_signal();
  }
}
/* USER CODE END 4 */
```

`HAL_GPIO_EXTI_Callback()` is shared by every EXTI pin. If the project already defines it, add the `ATTN_Pin` check to that one.

Under FreeRTOS, give a semaphore from the callback instead (with `xSemaphoreGiveFromISR()` and `portYIELD_FROM_ISR()`), and run the arm-and-handle loop in a task that takes the semaphore with a timeout: no wait the first time (to read Notes that arrived before the arm), then the check interval, or the retry interval after a failed re-arm.

With another vendor's HAL, the shape is the same: a rising-edge interrupt on the `ATTN` GPIO whose handler only sets a `volatile` flag (or gives a semaphore), and the requests in the main loop or a task.
