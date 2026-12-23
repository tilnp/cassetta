import { Link } from "react-router";

// SetupFirst is the message for what needs the account the setup names (the problem type setup-required).
export function SetupFirst() {
  return (
    <span>
      Cassetta has no ListenBrainz account yet.{" "}
      <Link to="/setup" className="underline underline-offset-2">
        Finish the setup
      </Link>{" "}
      first.
    </span>
  );
}
