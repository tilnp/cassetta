import { Navigate, useSearchParams } from "react-router";

import { useLogin, useSession } from "../../api/session";
import { Page } from "../../components/Page";
import { safeNext } from "./next";
import { SignInForm } from "./SignInForm";

// LoginPage is /login (docs/design.md, Sign in): the sign-in form alone, centred; the pages that need the admin send
// a guest here with ?next=.
export function LoginPage() {
  const session = useSession();
  const login = useLogin();
  const [params] = useSearchParams();
  const next = safeNext(params.get("next"));

  // Signed in already, or just now in another tab.
  if (session.data?.role === "admin" && !login.isSuccess) return <Navigate to={next} replace />;

  return (
    <Page title="Sign in" narrow>
      <SignInForm
        login={login}
        next={next}
        className="border-border bg-surface rounded-lg border p-5 sm:p-6"
      />
    </Page>
  );
}
