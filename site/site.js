(function () {
  var tabs = document.querySelectorAll(".showcase-tab");
  var img = document.getElementById("showcase-img");
  var cap = document.getElementById("showcase-caption");
  if (!tabs.length || !img || !cap) return;

  tabs.forEach(function (tab) {
    tab.addEventListener("click", function () {
      var src = tab.getAttribute("data-src");
      var alt = tab.getAttribute("data-alt");
      var text = tab.getAttribute("data-caption");
      tabs.forEach(function (t) {
        t.setAttribute("aria-selected", t === tab ? "true" : "false");
      });
      if (src) img.setAttribute("src", src);
      if (alt) img.setAttribute("alt", alt);
      if (text) cap.textContent = text;
    });
  });
})();
