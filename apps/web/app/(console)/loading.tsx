import { BrandLoader } from "@/components/shell/logo";

// Shown while a console page's code loads on navigation.
export default function ConsoleLoading() {
  return <BrandLoader label="Loading" className="min-h-[60vh]" />;
}
