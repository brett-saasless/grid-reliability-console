// PublicNote sits under every free-text field: a workspace link is public,
// so what is typed must be fictional.
export function PublicNote() {
  return (
    <span className="small muted public-note">
      Public workspace: fictional data only, no real names or details.
    </span>
  );
}
