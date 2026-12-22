import { PolicyPageView, policyMetadata } from "@/components/policy-page";

export const generateMetadata = ({ params }: PageProps<"/[lang]/terms">) => policyMetadata(params, "terms");

export default function Page({ params }: PageProps<"/[lang]/terms">) {
  return <PolicyPageView params={params} page="terms" />;
}
