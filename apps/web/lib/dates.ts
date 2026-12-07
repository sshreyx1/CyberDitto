// Dates on the public site render the same on the server and in every
// browser: fixed locale and UTC, so static pages never mismatch on hydrate.
const long = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });

export function formatLongDate(isoDate: string): string {
  return long.format(new Date(`${isoDate}T00:00:00Z`));
}
