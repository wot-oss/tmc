gitbook.push(function () {
  function updateHeader() {
    const header = document.querySelector(".book-header");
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
  }

  gitbook.events.bind("page.change", updateHeader);
  updateHeader();
});
