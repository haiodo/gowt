/// <reference path="./gowt.d.ts" />
(function () {
  var title = document.getElementById("title");
  var article = document.getElementById("doc");
  var recent = document.getElementById("recent");
  var status = document.getElementById("status");
  var current = null;

  function showDoc(doc) {
    current = doc;
    title.textContent = doc.title;
    article.textContent = doc.body;
    status.textContent = "";
  }

  function showRecent(titles) {
    recent.replaceChildren();
    if (!titles.length) {
      var empty = document.createElement("li");
      empty.className = "empty";
      empty.textContent = "Nothing yet";
      recent.appendChild(empty);
      return;
    }
    titles.forEach(function (name) {
      var item = document.createElement("li");
      item.textContent = name;
      recent.appendChild(item);
    });
  }

  function loadRecent() {
    return window.gowt.invoke("recent").then(showRecent, function (err) {
      status.textContent = err.message;
    });
  }

  document.getElementById("save").addEventListener("click", function () {
    if (!current) return;
    window.gowt.invoke("save", {id: current.id}).then(function (reply) {
      status.textContent = "Saved " + reply.title;
      return loadRecent();
    }).catch(function (err) {
      status.textContent = err.message;
    });
  });

  window.gowt.on("doc", showDoc);
  loadRecent();
})();
