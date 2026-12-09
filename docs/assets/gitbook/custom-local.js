gitbook.push(function () {
  function updateHeader() {
    const header = document.querySelector(".book-header");
    if (!header) {
      return;
    }
    const title = header.querySelector("h1 a");
    if (title) {
      title.replaceWith(document.createTextNode(title.textContent));
    }

    header.querySelectorAll("a.pull-right").forEach(function (link) {
      link.remove();
    });
    header.querySelector(".fa-share-alt")?.closest(".dropdown")?.remove();

    const repository = document.createElement("a");
    repository.className = "btn pull-right";
    repository.href = "https://github.com/wot-oss/tmc";
    repository.title = "wot-oss/tmc: A CLI Client for ThingModel Catalogs";
    repository.setAttribute("aria-label", repository.title);

    const icon = document.createElement("i");
    icon.className = "fa fa-github";
    icon.style.fontSize = "24px";
    icon.style.verticalAlign = "middle";
    icon.setAttribute("aria-hidden", "true");
    repository.append(icon);
    header.prepend(repository);

    // Right-floated, so DOM order is reversed: github, next, prev
    let anchor = repository;
    [".navigation-next", ".navigation-prev"].forEach(function (selector) {
      const original = document.querySelector(".body-inner " + selector);
      if (!original) {
        return;
      }
      original.draggable = false;
      const button = document.createElement("a");
      button.className = "btn pull-right tmc-header-nav";
      button.href = original.href;
      button.draggable = false;
      button.setAttribute("aria-label", original.getAttribute("aria-label"));
      button.title = original.getAttribute("aria-label");
      button.innerHTML = original.innerHTML;
      anchor.after(button);
      anchor = button;
    });
  }

  // Keep the fixed "next" arrow from covering the content scrollbar
  function updateScrollbarWidth() {
    const inner = document.querySelector(".body-inner");
    if (inner) {
      document
        .querySelector(".book-body")
        .style.setProperty(
          "--tmc-scrollbar-width",
          inner.offsetWidth - inner.clientWidth + "px",
        );
    }
  }

  const SIDEBAR_SNAP_WIDTH = 120;
  let draggingSidebar = false;
  let dragStart = null;

  window.addEventListener(
    "mousedown",
    function (event) {
      draggingSidebar = !!event.target.closest(".divider-content-summary");
      if (draggingSidebar) {
        const summary = document.querySelector(".book-summary");
        const body = document.querySelector(".book-body");
        dragStart = {
          grab: summary.offsetWidth - event.pageX,
          summaryWidth: summary.style.width,
          bodyLeft: body.style.left,
        };
      }
    },
    true,
  );

  function snapSidebarClosed() {
    // Restore the pre-drag width so reopening brings the sidebar back at its old size
    document.querySelector(".book-summary").style.width =
      dragStart.summaryWidth;
    document.querySelector(".book-body").style.left = dragStart.bodyLeft;
    draggingSidebar = false;
    // Let the splitter save its state, then close through the toggle so both the theme and splitter update
    document.body.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
    document
      .querySelector(".book-header .fa-align-justify")
      ?.parentElement.click();
  }

  window.addEventListener(
    "mouseup",
    function () {
      draggingSidebar = false;
    },
    true,
  );

  window.addEventListener(
    "mousemove",
    function (event) {
      if (!draggingSidebar) {
        return;
      }
      // Button was released outside the window, so the splitter never saw a mouseup
      if (event.buttons === 0) {
        draggingSidebar = false;
        document.body.dispatchEvent(
          new MouseEvent("mouseup", { bubbles: true }),
        );
        return;
      }
      if (event.pageX + dragStart.grab < SIDEBAR_SNAP_WIDTH) {
        snapSidebarClosed();
      }
    },
    true,
  );

  gitbook.events.bind("page.change", updateHeader);
  gitbook.events.bind("page.change", updateScrollbarWidth);
  const mobileLayout = window.matchMedia("(max-width: 600px)");
  function closeSidebarOnMobile() {
    if (mobileLayout.matches) {
      gitbook.sidebar.toggle(false, false);
    }
  }
  mobileLayout.addEventListener("change", closeSidebarOnMobile);
  gitbook.events.bind("start", closeSidebarOnMobile);
  window.addEventListener("resize", updateScrollbarWidth);
  updateHeader();
  updateScrollbarWidth();
});
