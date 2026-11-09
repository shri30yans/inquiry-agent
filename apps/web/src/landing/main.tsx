import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { ThemeProvider } from "@/shared/lib/theme";
import "@/shared/styles/theme.css";
import { LandingPage } from "./LandingPage";

const container = document.getElementById("root");
if (!container) throw new Error("Landing root element is missing");

createRoot(container).render(
  <StrictMode>
    <ThemeProvider>
      <LandingPage />
    </ThemeProvider>
  </StrictMode>,
);
