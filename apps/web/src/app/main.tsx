import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "react-router";
import { ToastProvider } from "@/shared/ui/Toast";
import { recordAuthState, supabase } from "@/shared/api/supabase";
import "@/shared/styles/base.css";
import { createQueryClient } from "./queryClient";
import { createAuthCacheHandler } from "./sessionCache";
import { router } from "./router";

const container = document.getElementById("root");
if (!container) throw new Error("Application root element is missing");

const queryClient = createQueryClient();
const handleAuthCache = createAuthCacheHandler(queryClient);
supabase.auth.onAuthStateChange((event, session) => {
  recordAuthState(event);
  // Let Supabase release its auth lock before a query reads the session again.
  queueMicrotask(() => {
    handleAuthCache(event, session?.user.id);
  });
});

createRoot(container).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <RouterProvider router={router} />
      </ToastProvider>
    </QueryClientProvider>
  </StrictMode>,
);
