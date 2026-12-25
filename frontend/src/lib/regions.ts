/** Regions with a place name, most used first within each continent. */
export const regions: Record<string, string> = {
  "eu-central-1": "Frankfurt",
  "eu-central-2": "Zürich",
  "eu-west-1": "Ireland",
  "eu-west-2": "London",
  "eu-west-3": "Paris",
  "eu-north-1": "Stockholm",
  "eu-south-1": "Milan",
  "eu-south-2": "Spain",
  "us-east-1": "N. Virginia",
  "us-east-2": "Ohio",
  "us-west-1": "N. California",
  "us-west-2": "Oregon",
  "ca-central-1": "Montréal",
  "ca-west-1": "Calgary",
  "mx-central-1": "Mexico",
  "sa-east-1": "São Paulo",
  "ap-south-1": "Mumbai",
  "ap-south-2": "Hyderabad",
  "ap-southeast-1": "Singapore",
  "ap-southeast-2": "Sydney",
  "ap-southeast-3": "Jakarta",
  "ap-southeast-4": "Melbourne",
  "ap-southeast-5": "Malaysia",
  "ap-southeast-7": "Thailand",
  "ap-northeast-1": "Tokyo",
  "ap-northeast-2": "Seoul",
  "ap-northeast-3": "Osaka",
  "ap-east-1": "Hong Kong",
  "ap-east-2": "Taipei",
  "me-south-1": "Bahrain",
  "me-central-1": "UAE",
  "il-central-1": "Tel Aviv",
  "af-south-1": "Cape Town",
};

/** Returns the regions as [code, label], with current even if it is unknown. */
export function regionOptions(current: string): [string, string][] {
  const options = Object.entries(regions).map(([code, place]): [string, string] => [code, `${code} (${place})`]);
  return current && !(current in regions) ? [[current, current], ...options] : options;
}
