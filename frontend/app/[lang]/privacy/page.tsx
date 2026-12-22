import { PolicyPageView, policyMetadata } from "@/components/policy-page";

export const generateMetadata = ({ params }: PageProps<"/[lang]/privacy">) => policyMetadata(params, "privacy");

export default function Page({ params }: PageProps<"/[lang]/privacy">) {
  return <PolicyPageView params={params} page="privacy" />;
}
