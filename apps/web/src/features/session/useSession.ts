import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { fetchSession, login, logout, selectAccount, sessionKey, signup, type Session, type SignupInput, type SignupResult } from "./api";

export function useSession() {
  return useQuery({ queryKey: sessionKey, queryFn: fetchSession, staleTime: 5 * 60_000 });
}

export function useLogin() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ email, password }: { email: string; password: string }) => login(email, password),
    onSuccess: (session: Session) => { client.setQueryData(sessionKey, session); },
  });
}

export function useSignup() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: SignupInput) => signup(input),
    onSuccess: (result: SignupResult) => {
      if (result.kind === "signed-in") client.setQueryData(sessionKey, result.session);
    },
  });
}

export function useLogout() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: logout,
    onSuccess: () => { client.clear(); client.setQueryData(sessionKey, null); },
  });
}

/** Changes the active account and drops data cached for the previous account. */
export function useSelectAccount() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ accountId }: { accountId: string }) => selectAccount(accountId),
    onSuccess: (session: Session) => {
      const previous = client.getQueryData<Session>(sessionKey);
      if (previous && previous.account.id !== session.account.id) {
        void client.cancelQueries();
        client.removeQueries({ predicate: (query) => query.queryKey[0] !== sessionKey[0] });
        client.getMutationCache().clear();
      }
      client.setQueryData(sessionKey, session);
    },
  });
}
