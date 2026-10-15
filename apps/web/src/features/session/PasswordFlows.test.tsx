import { beforeEach, describe, expect, it, vi } from "vitest";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { renderRoute, WORKSPACE_ID } from "@/test/render";
import { AuthPage } from "./AuthPage";
import { JoinPage } from "./JoinPage";
import { ResetPasswordPage } from "./RecoveryPages";

const auth = vi.hoisted(() => ({
  signup: vi.fn(),
  login: vi.fn(),
  logout: vi.fn(),
  join: vi.fn().mockResolvedValue(null),
  updatePassword: vi.fn().mockResolvedValue(undefined),
  recoverySession: true,
  getSession: vi.fn().mockResolvedValue({ data: { session: {} }, error: null }),
}));

vi.mock("./useSession", () => ({
  useSession: () => ({ isPending: false, isError: false, data: null }),
  useLogin: () => ({ isPending: false, mutate: auth.login }),
  useSignup: () => ({ isPending: false, mutate: auth.signup }),
  useLogout: () => ({ isPending: false, isError: false, mutate: auth.logout }),
}));

vi.mock("./api", () => ({
  sessionKey: ["session"],
  signupWithInvitation: auth.join,
  updatePassword: auth.updatePassword,
  loginAndJoin: vi.fn(),
  resendSignupConfirmation: vi.fn(),
  requestPasswordReset: vi.fn(),
}));

vi.mock("./invitations", () => ({
  takeInvitationToken: () => "invite-token",
  previewInvitation: vi.fn().mockResolvedValue({
    workspace_id: WORKSPACE_ID,
    workspace_name: "Acme",
    role: "agent",
    expires_at: "2026-10-21T00:00:00Z",
  }),
  acceptInvitation: vi.fn(),
}));

vi.mock("@/shared/api/supabase", () => ({
  hasSupabaseConfig: () => true,
  hasPasswordRecoverySession: () => auth.recoverySession,
  subscribeAuthState: () => () => undefined,
  supabase: { auth: { getSession: auth.getSession } },
}));

beforeEach(() => {
  vi.clearAllMocks();
  auth.signup.mockImplementation((_input: unknown, callbacks: { onSuccess: (result: { kind: "confirmation-requested" }) => void }) => {
    callbacks.onSuccess({ kind: "confirmation-requested" });
  });
  auth.updatePassword.mockResolvedValue(undefined);
  auth.recoverySession = true;
  auth.getSession.mockResolvedValue({ data: { session: {} }, error: null });
});

describe("provider-owned password policy", () => {
  it("submits account signup without asking for a workspace name", async () => {
    renderRoute("/app/signup", "/app/signup", <AuthPage mode="signup" />);
    await userEvent.type(screen.getByLabelText("Your name"), "Alex");
    await userEvent.type(screen.getByLabelText("Work email"), "alex@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "short7");
    await userEvent.click(screen.getByRole("button", { name: "Create account" }));

    expect(auth.signup).toHaveBeenCalledWith(
      { name: "Alex", email: "alex@example.com", password: "short7" },
      expect.anything(),
    );
    expect(screen.queryByLabelText("Business name")).not.toBeInTheDocument();
  });

  it("shows a generic confirmation request without claiming delivery or revealing account state", async () => {
    renderRoute("/app/signup", "/app/signup", <AuthPage mode="signup" />);
    await userEvent.type(screen.getByLabelText("Your name"), "Alex");
    await userEvent.type(screen.getByLabelText("Work email"), "alex@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "short7");
    await userEvent.click(screen.getByRole("button", { name: "Create account" }));

    const confirmation = await screen.findByText(/If this address can create a new account/);
    expect(confirmation).toHaveAttribute("role", "status");
    expect(confirmation).not.toHaveTextContent("confirmation has been requested");
    expect(screen.getByRole("button", { name: "Resend confirmation email" })).toBeInTheDocument();
  });

  it("renders provider authentication errors in the form", async () => {
    auth.login.mockImplementation((_input: unknown, callbacks: { onError: (error: unknown) => void }) => {
      callbacks.onError(new Error("Invalid credentials"));
    });
    renderRoute("/app/login", "/app/login", <AuthPage mode="login" />);
    await userEvent.type(screen.getByLabelText("Work email"), "alex@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "wrong");
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("Invalid credentials");
  });

  it("submits an invitation signup below the former minimum", async () => {
    renderRoute("/app/join", "/app/join", <JoinPage />);
    await userEvent.type(await screen.findByLabelText("Your name"), "Alex");
    await userEvent.type(screen.getByLabelText("Work email"), "alex@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "short7");
    await userEvent.click(screen.getByRole("button", { name: "Create account and join" }));

    await waitFor(() => {
      expect(auth.join).toHaveBeenCalledWith({ token: "invite-token", name: "Alex", email: "alex@example.com", password: "short7" });
    });
    expect(await screen.findByText(/If this address can create an account/)).toBeInTheDocument();
  });

  it("submits matching recovery passwords below the former minimum", async () => {
    renderRoute("/app/reset-password", "/app/reset-password", <ResetPasswordPage />);
    await userEvent.type(await screen.findByLabelText("New password"), "short7");
    await userEvent.type(screen.getByLabelText("Confirm password"), "short7");
    await userEvent.click(screen.getByRole("button", { name: "Update password" }));

    expect(auth.updatePassword).toHaveBeenCalledWith("short7");
    expect(await screen.findByRole("heading", { name: "Password updated" })).toBeInTheDocument();
  });

  it("still requires matching recovery passwords", async () => {
    renderRoute("/app/reset-password", "/app/reset-password", <ResetPasswordPage />);
    await userEvent.type(await screen.findByLabelText("New password"), "short7");
    await userEvent.type(screen.getByLabelText("Confirm password"), "other7");
    await userEvent.click(screen.getByRole("button", { name: "Update password" }));

    expect(screen.getByRole("alert")).toHaveTextContent("The passwords do not match.");
    expect(auth.updatePassword).not.toHaveBeenCalled();
  });

  it("shows a provider policy rejection without reporting success", async () => {
    auth.updatePassword.mockRejectedValue(new Error("Password rejected by the authentication provider."));
    renderRoute("/app/reset-password", "/app/reset-password", <ResetPasswordPage />);
    await userEvent.type(await screen.findByLabelText("New password"), "short7");
    await userEvent.type(screen.getByLabelText("Confirm password"), "short7");
    await userEvent.click(screen.getByRole("button", { name: "Update password" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("Password rejected by the authentication provider.");
    expect(screen.queryByRole("heading", { name: "Password updated" })).not.toBeInTheDocument();
  });

  it("does not show the recovery form for a normal signed-in session", async () => {
    auth.recoverySession = false;
    renderRoute("/app/reset-password", "/app/reset-password", <ResetPasswordPage />);

    expect(await screen.findByRole("heading", { name: "This reset link has expired" })).toBeInTheDocument();
    expect(screen.queryByLabelText("New password")).not.toBeInTheDocument();
    expect(auth.updatePassword).not.toHaveBeenCalled();
  });

  it("does not show the recovery form when the session is missing", async () => {
    auth.getSession.mockResolvedValue({ data: { session: null }, error: null });
    renderRoute("/app/reset-password", "/app/reset-password", <ResetPasswordPage />);

    expect(await screen.findByRole("heading", { name: "This reset link has expired" })).toBeInTheDocument();
    expect(screen.queryByLabelText("New password")).not.toBeInTheDocument();
    expect(auth.updatePassword).not.toHaveBeenCalled();
  });
});
