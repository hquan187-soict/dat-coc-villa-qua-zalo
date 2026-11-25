/** Browser entry point: mounts <App /> into #app. */
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "zmp-ui/zaui.css";
import "@fontsource/be-vietnam-pro/400.css";
import "@fontsource/be-vietnam-pro/600.css";
import "@fontsource/be-vietnam-pro/700.css";
import "./styles/ctv_theme.css";
import "./styles/ctv_checkin.css";
import { CtvApp } from "./app";

const mount = document.getElementById("app");
if (!mount) throw new Error("missing #app mount point");
createRoot(mount).render(
  <StrictMode>
    <CtvApp />
  </StrictMode>,
);
