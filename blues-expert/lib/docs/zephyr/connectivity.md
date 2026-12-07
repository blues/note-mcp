# Zephyr Notecard Connectivity

The Notecard-side guidance below is shared with the other note-c based SDKs. On Zephyr:

- `PRODUCT_UID` in the examples is `CONFIG_BLUES_NOTEHUB_PRODUCT_UID` from `prj.conf`.
- Retry startup configuration from `main()` or a thread with `k_sleep()` between attempts:

```c
while (!notecard_configure()) {
    LOG_WRN("Notecard not configured, retrying");
    k_sleep(K_SECONDS(1));
}
```

## ATTN Interrupts on Zephyr

note-zephyr's devicetree binding has no `ATTN` property, so describe the GPIO wired to the Notecard's `ATTN` pin in the `zephyr,user` node of the board overlay. Replace the controller and pin with the GPIO actually wired to `ATTN`:

```dts
/ {
	zephyr,user {
		attn-gpios = <&gpiob 5 GPIO_ACTIVE_HIGH>;
	};
};
```

Configure a rising-edge interrupt on it, and have the callback do nothing but give a semaphore. A thread waits on the semaphore and sends the Notecard requests (`armAttn()`, `rearmAttn()`, and `handleAttn()` from the [Interrupt-Driven Inbound](#interrupt-driven-inbound-with-the-attn-pin) section below). NEVER send Notecard requests from the GPIO callback: it runs in interrupt context.

Add this code, and the shared helpers it calls, to `src/notecard.c`, which already includes `note.h` and registers the `notecard` log module (see `best_practices`). The helpers are `static`, so they must be in the same file. Declare `void notecard_attn_loop(void);` in `notecard.h`.

```c
#include <zephyr/kernel.h>
#include <zephyr/drivers/gpio.h>

static const struct gpio_dt_spec attn =
    GPIO_DT_SPEC_GET(DT_PATH(zephyr_user), attn_gpios);
static struct gpio_callback attn_cb;
static K_SEM_DEFINE(attn_sem, 0, 1);

// Interrupt context: only signal the thread.
static void attn_isr(const struct device *port, struct gpio_callback *cb,
                     gpio_port_pins_t pins)
{
    k_sem_give(&attn_sem);
}

static int attn_setup(void)
{
    if (!gpio_is_ready_dt(&attn)) {
        LOG_ERR("ATTN GPIO not ready");
        return -ENODEV;
    }
    int err = gpio_pin_configure_dt(&attn, GPIO_INPUT);
    if (err == 0) {
        err = gpio_pin_interrupt_configure_dt(&attn, GPIO_INT_EDGE_RISING);
    }
    if (err != 0) {
        LOG_ERR("ATTN GPIO setup failed: %d", err);
        return err;
    }
    gpio_init_callback(&attn_cb, attn_isr, BIT(attn.pin));
    return gpio_add_callback(attn.port, &attn_cb);
}

// Run from main() or a dedicated thread, after notecard_configure() succeeds.
void notecard_attn_loop(void)
{
    if (attn_setup() != 0) {
        return;
    }
    while (!armAttn()) {
        LOG_WRN("ATTN not armed, retrying");
        k_sleep(K_SECONDS(1));
    }

    // Don't wait the first time: read any Notes that arrived before the arm.
    k_timeout_t wait = K_NO_WAIT;
    while (1) {
        k_sem_take(&attn_sem, wait);
        // handleAttn() re-arms with rearmAttn(), then drains the inbound
        // Notefile. If re-arming failed, ATTN can't fire, so retry soon.
        // Otherwise wake on ATTN, or check anyway every 10 minutes.
        if (handleAttn()) {
            wait = K_MINUTES(10);
        } else {
            LOG_WRN("ATTN not re-armed, retrying");
            wait = K_SECONDS(5);
        }
    }
}
```

The `ATTN` pin is driven push-pull by the Notecard, so no pull resistor is needed.
