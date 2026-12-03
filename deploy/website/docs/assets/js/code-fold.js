// A long code block shows its first lines and a button that shows the rest,
// so a page stays readable while the whole example is one click away.
// Without JavaScript every block shows in full. Blocks that already fold,
// inside <details>, are left alone. It runs again when htmx swaps in another
// page.
(() => {
    // Blocks with more lines than this fold; folded, about twelve show.
    const longest = 18;

    let count = 0;

    function lineCount(pre) {
        return pre.textContent.replace(/\n+$/, "").split("\n").length;
    }

    function fold() {
        document.querySelectorAll(".module-article pre").forEach((pre) => {
            if (pre.closest(".code-fold, details")) {
                return;
            }

            const lines = lineCount(pre);
            if (lines <= longest) {
                return;
            }

            count++;
            pre.id = pre.id || `code-fold-${count}`;

            const wrap = document.createElement("div");
            wrap.className = "code-fold";
            pre.before(wrap);
            wrap.append(pre);

            const button = document.createElement("button");
            button.type = "button";
            button.className = "code-fold-toggle";
            button.setAttribute("aria-controls", pre.id);
            wrap.append(button);

            const show = (open) => {
                wrap.classList.toggle("is-folded", !open);
                button.setAttribute("aria-expanded", String(open));
                button.textContent = open ? "Show less" : `Show all ${lines} lines`;
            };

            button.addEventListener("click", () => {
                const open = wrap.classList.contains("is-folded");

                show(open);

                // Folding a long block again keeps its start in sight.
                if (!open && wrap.getBoundingClientRect().top < 0) {
                    wrap.scrollIntoView({ block: "start" });
                }
            });

            show(false);
        });
    }

    document.addEventListener("DOMContentLoaded", fold);
    // htmx 4 fires htmx:after:swap when it swapped in another page.
    document.addEventListener("htmx:after:swap", () => requestAnimationFrame(fold));
})();
