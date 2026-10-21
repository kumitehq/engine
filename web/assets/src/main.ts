import "~/css/main.css";
import "htmx.org"; // side-effect: auto-attaches to document on DOMContentLoaded

const boot = () => {
  if (document.getElementById("terminal")) {
    void import("./terminal");
    return;
  }

  if (document.querySelector("[data-drill-demo]")) {
    void import("./landing");
  }
};

boot();
