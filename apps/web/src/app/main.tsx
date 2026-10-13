import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "react-router";
import { ToastProvider } from "@/shared/ui/Toast";
import "@/shared/styles/base.css";
import { createQueryClient } from "./queryClient";
import { router } from "./router";

const container = document.getElementById("root");
if (!container) throw new Error("Application root element is missing");

createRoot(container).render(
  <StrictMode>
    <QueryClientProvider client={createQueryClient()}>
      <ToastProvider>
        <RouterProvider router={router} />
      </ToastProvider>
    </QueryClientProvider>
  </StrictMode>,
);
