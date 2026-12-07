import type { ComponentProps } from "react";
import { cn } from "../cn";

/** Wraps a table so wide content scrolls inside its panel, not the page. */
export function TableContainer({ className, ...props }: ComponentProps<"div">) {
  return <div className={cn("relative w-full overflow-x-auto", className)} {...props} />;
}

export function Table({ className, ...props }: ComponentProps<"table">) {
  return <table className={cn("w-full border-collapse text-left text-sm", className)} {...props} />;
}

export function THead({ className, ...props }: ComponentProps<"thead">) {
  return <thead className={cn("[&_tr]:border-b [&_tr]:border-line", className)} {...props} />;
}

export function TBody({ className, ...props }: ComponentProps<"tbody">) {
  return <tbody className={cn("[&_tr:last-child]:border-0", className)} {...props} />;
}

export function TR({ className, ...props }: ComponentProps<"tr">) {
  return (
    <tr
      className={cn("border-b border-line transition-colors duration-75 data-[interactive=true]:cursor-pointer data-[interactive=true]:hover:bg-hover data-[selected=true]:bg-active", className)}
      {...props}
    />
  );
}

export function TH({ className, ...props }: ComponentProps<"th">) {
  return (
    <th
      className={cn("h-8 whitespace-nowrap px-3 text-2xs font-medium uppercase tracking-[0.04em] text-subtle first:pl-4 last:pr-4", className)}
      {...props}
    />
  );
}

export function TD({ className, ...props }: ComponentProps<"td">) {
  return <td className={cn("h-10 px-3 align-middle first:pl-4 last:pr-4", className)} {...props} />;
}
