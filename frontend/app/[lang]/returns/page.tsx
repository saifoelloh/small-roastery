import { PolicyPageView, policyMetadata } from "@/components/policy-page";

export const generateMetadata = ({ params }: PageProps<"/[lang]/returns">) => policyMetadata(params, "returns");

export default function Page({ params }: PageProps<"/[lang]/returns">) {
  return <PolicyPageView params={params} page="returns" />;
}
