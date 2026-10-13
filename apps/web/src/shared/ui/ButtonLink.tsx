import type { ReactNode } from "react";
import { Link, type LinkProps } from "react-router";
import { buttonClassName, type ButtonSize, type ButtonVariant } from "./Button";

interface ButtonLinkProps extends LinkProps {
  variant?: ButtonVariant;
  size?: ButtonSize;
  icon?: ReactNode;
}

/** Navigation that looks like a button. Use it when an action opens a route rather than doing something in place. */
export function ButtonLink({ variant = "secondary", size = "md", icon, className, children, ...rest }: ButtonLinkProps) {
  return (
    <Link {...rest} className={buttonClassName(variant, size, className)}>
      {icon}
      {children}
    </Link>
  );
}
