// "On this page" of a guide follows the reader: it marks the link of the
// section in view with aria-current="location", and in the bar of a narrow
// screen scrolls that link into sight. It starts again when htmx swaps in
// another page.
(() => {
    // How far below the top of the window a heading counts as passed: below
    // the header and the bar.
    const line = 140;

    let stop = () => {};

    function start() {
        stop();
        stop = () => {};

        const toc = document.querySelector(".guide-toc");
        if (!toc) {
            return;
        }

        const list = toc.querySelector("ol");
        const sections = [...toc.querySelectorAll('ol a[href^="#"]')]
            .map((link) => ({ link, heading: document.getElementById(decodeURIComponent(link.hash.slice(1))) }))
            .filter((section) => section.heading);

        if (!list || sections.length === 0) {
            return;
        }

        let current = null;
        let queued = false;

        function mark() {
            queued = false;

            let active = sections[0];

            for (const section of sections) {
                if (section.heading.getBoundingClientRect().top <= line) {
                    active = section;
                }
            }

            // At the end of the page the last section is in view, however
            // short it is.
            if (window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 2) {
                active = sections[sections.length - 1];
            }

            if (active === current) {
                return;
            }

            if (current) {
                current.link.removeAttribute("aria-current");
            }

            active.link.setAttribute("aria-current", "location");
            current = active;

            // The bar scrolls sideways; the column does not.
            if (list.scrollWidth > list.clientWidth) {
                const left = active.link.getBoundingClientRect().left - list.getBoundingClientRect().left + list.scrollLeft;

                list.scrollTo({ left: Math.max(0, left - 16), behavior: "smooth" });
            }
        }

        function queue() {
            if (!queued) {
                queued = true;
                requestAnimationFrame(mark);
            }
        }

        window.addEventListener("scroll", queue, { passive: true });
        window.addEventListener("resize", queue);
        mark();

        stop = () => {
            window.removeEventListener("scroll", queue);
            window.removeEventListener("resize", queue);
        };
    }

    document.addEventListener("DOMContentLoaded", start);
    // htmx 4 fires htmx:after:swap when it swapped in another page.
    document.addEventListener("htmx:after:swap", () => requestAnimationFrame(start));
})();
