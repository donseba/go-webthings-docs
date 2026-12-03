package main

import (
	"fmt"
	"time"

	"github.com/mxschmitt/playwright-go"
)

// hand acts in a page as a reader does. In a recorded clip it shows what it
// does: a drawn cursor glides to what it acts on, that gets an orange ring,
// a click leaves a ring where it pressed, and it takes its time. Otherwise it
// acts at once.
type hand struct {
	page playwright.Page
	show bool
	// x and y are where the cursor is.
	x, y float64
}

// The pauses of a clip: after an action, and on a page that just opened.
const (
	afterAction = 900 * time.Millisecond
	onArrival   = 1200 * time.Millisecond
)

// newHand returns the hand for page; with show, it starts with the cursor in
// the middle of the window.
func newHand(page playwright.Page, show bool) (*hand, error) {
	h := &hand{page: page, show: show}

	if show {
		h.x = float64(viewport.Width) / 2
		h.y = float64(viewport.Height) / 2

		if err := page.Mouse().Move(h.x, h.y); err != nil {
			return nil, err
		}
	}

	return h, nil
}

// pause waits for d in a clip.
func (h *hand) pause(d time.Duration) {
	if h.show {
		time.Sleep(d)
	}
}

// goTo opens url and, in a clip, lets it be seen, with the cursor where it
// was.
func (h *hand) goTo(url string) error {
	if _, err := h.page.Goto(url); err != nil {
		return err
	}

	if err := settle(h.page); err != nil {
		return err
	}

	if h.show {
		if err := h.page.Mouse().Move(h.x, h.y+1); err != nil {
			return err
		}

		if err := h.page.Mouse().Move(h.x, h.y); err != nil {
			return err
		}
	}

	h.pause(onArrival)

	return nil
}

// point glides the cursor to target and rings it, so the clip shows what
// happens next.
func (h *hand) point(target playwright.Locator) error {
	if !h.show {
		return nil
	}

	if err := target.ScrollIntoViewIfNeeded(); err != nil {
		return err
	}

	box, err := target.BoundingBox()
	if err != nil {
		return err
	}

	if box == nil {
		return fmt.Errorf("the target is not on the page")
	}

	x := box.X + box.Width/2
	y := box.Y + box.Height/2

	const steps = 28

	for i := 1; i <= steps; i++ {
		f := float64(i) / steps
		// Ease in and out, as a hand moves.
		f = f * f * (3 - 2*f)

		if err := h.page.Mouse().Move(h.x+(x-h.x)*f, h.y+(y-h.y)*f); err != nil {
			return err
		}

		time.Sleep(18 * time.Millisecond)
	}

	h.x, h.y = x, y

	if _, err := target.Evaluate(`el => el.classList.add("tutorial-target")`, nil); err != nil {
		return err
	}

	time.Sleep(700 * time.Millisecond)

	return nil
}

// unmark takes the ring off target, if it is still on the page.
func (h *hand) unmark(target playwright.Locator) {
	if h.show {
		_, _ = target.Evaluate(`el => el.classList.remove("tutorial-target")`, nil, playwright.LocatorEvaluateOptions{Timeout: playwright.Float(500)})
	}
}

// clickOn points at target and clicks it.
func (h *hand) clickOn(target playwright.Locator) error {
	if err := h.point(target); err != nil {
		return err
	}

	if h.show {
		// A press long enough for its ring to show.
		if err := h.page.Mouse().Down(); err != nil {
			return err
		}

		time.Sleep(150 * time.Millisecond)

		h.unmark(target)

		if err := h.page.Mouse().Up(); err != nil {
			return err
		}
	} else if err := target.Click(); err != nil {
		return err
	}

	if err := settle(h.page); err != nil {
		return err
	}

	h.pause(afterAction)

	return nil
}

// click clicks the button or link named name, as the package's click does.
func (h *hand) click(name string) error {
	if err := h.clickOn(named(h.page, name)); err != nil {
		return fmt.Errorf("%q: %w", name, err)
	}

	return nil
}

// fill points at field and fills it with value.
func (h *hand) fill(field playwright.Locator, value string) error {
	if err := h.point(field); err != nil {
		return err
	}

	if err := field.Fill(value); err != nil {
		return err
	}

	h.unmark(field)
	h.pause(afterAction)

	return nil
}

// tick points at a checkbox and ticks it.
func (h *hand) tick(box playwright.Locator) error {
	if err := h.point(box); err != nil {
		return err
	}

	if err := box.SetChecked(true); err != nil {
		return err
	}

	h.unmark(box)
	h.pause(afterAction)

	return nil
}

// choose points at a list and chooses value in it.
func (h *hand) choose(field playwright.Locator, value string) error {
	if err := h.point(field); err != nil {
		return err
	}

	if err := selectOption(field, value); err != nil {
		return err
	}

	h.unmark(field)
	h.pause(afterAction)

	return nil
}

// typeText types text where the focus is, in a clip at the pace of a reader
// who knows what to write.
func (h *hand) typeText(text string) error {
	delay := 18.0
	if h.show {
		delay = 55
	}

	return h.page.Keyboard().Type(text, playwright.KeyboardTypeOptions{Delay: playwright.Float(delay)})
}

// confirmIfAsked confirms when the admin asks whether to go on.
func (h *hand) confirmIfAsked() error {
	open, err := h.page.Locator("dialog[open]").Count()
	if err != nil || open == 0 {
		return err
	}

	return h.click("Confirm")
}

// cursorScript draws the cursor and the rings of a clip in every page of its
// context: the recording shows the page, not the system's cursor.
const cursorScript = `(() => {
    if (window.__tutorialCursor) {
        return;
    }

    window.__tutorialCursor = true;

    function setup() {
        const style = document.createElement("style");
        style.textContent = ` + "`" + `
            #tutorial-cursor { position: fixed; left: 0; top: 0; z-index: 2147483647; width: 26px; height: 26px; pointer-events: none; }
            .tutorial-press { position: fixed; z-index: 2147483646; width: 46px; height: 46px; margin: -23px 0 0 -23px; border: 3px solid #f97316; border-radius: 50%; pointer-events: none; animation: tutorial-press .7s ease-out forwards; }
            @keyframes tutorial-press { from { transform: scale(.3); opacity: 1; } to { transform: scale(1.5); opacity: 0; } }
            .tutorial-target { outline: 3px solid #f97316 !important; outline-offset: 3px !important; }
        ` + "`" + `;
        document.head.append(style);

        const cursor = document.createElement("div");
        cursor.id = "tutorial-cursor";
        // Hidden until it knows where it is, not in the corner.
        cursor.style.display = "none";
        cursor.innerHTML = '<svg viewBox="0 0 26 26" width="26" height="26"><path d="M3 2l17 11-7.5 1.5L16.5 23l-3.6 1.6-4-8.4L3 21z" fill="#111" stroke="#fff" stroke-width="1.6" stroke-linejoin="round"/></svg>';
        document.body.append(cursor);

        const place = (x, y) => {
            cursor.style.display = "";
            cursor.style.transform = "translate(" + (x - 3) + "px, " + (y - 2) + "px)";
        };

        const last = JSON.parse(sessionStorage.getItem("tutorial-cursor") || "null");
        if (last) {
            place(last.x, last.y);
        }

        document.addEventListener("mousemove", (event) => {
            place(event.clientX, event.clientY);
            sessionStorage.setItem("tutorial-cursor", JSON.stringify({ x: event.clientX, y: event.clientY }));
        }, true);

        document.addEventListener("mousedown", (event) => {
            const press = document.createElement("div");
            press.className = "tutorial-press";
            press.style.left = event.clientX + "px";
            press.style.top = event.clientY + "px";
            document.body.append(press);
            setTimeout(() => press.remove(), 800);
        }, true);
    }

    if (document.readyState === "loading") {
        document.addEventListener("DOMContentLoaded", setup);
    } else {
        setup();
    }
})();`
