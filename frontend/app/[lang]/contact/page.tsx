import { PolicyPageView, policyMetadata } from "@/components/policy-page";

export const generateMetadata = ({ params }: PageProps<"/[lang]/contact">) => policyMetadata(params, "contact");

export default function Page({ params }: PageProps<"/[lang]/contact">) {
  return <PolicyPageView params={params} page="contact" />;
}
