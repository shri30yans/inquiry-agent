import * as React from "react";
import { Controller, FormProvider, useFormContext, type ControllerProps, type FieldPath, type FieldValues } from "react-hook-form";
import { Slot } from "@radix-ui/react-slot";
import { Label } from "./label";
import { cn } from "@/shared/lib/cn";
const Form = FormProvider;
type FormFieldContextValue<TFieldValues extends FieldValues = FieldValues, TName extends FieldPath<TFieldValues> = FieldPath<TFieldValues>> = { name: TName };
const FormFieldContext = React.createContext<FormFieldContextValue>({} as FormFieldContextValue);
export function FormField<T extends FieldValues, N extends FieldPath<T>>(props: ControllerProps<T, N>) { return <FormFieldContext.Provider value={{ name: props.name }}><Controller {...props} /></FormFieldContext.Provider>; }
type FormItemContextValue = { id: string };
const FormItemContext = React.createContext<FormItemContextValue>({} as FormItemContextValue);
export function useFormField() { const field = React.useContext(FormFieldContext); const item = React.useContext(FormItemContext); const { getFieldState, formState } = useFormContext(); const state = getFieldState(field.name, formState); return { ...state, name: field.name, formItemId: `${item.id}-form-item`, formDescriptionId: `${item.id}-form-description`, formMessageId: `${item.id}-form-message` }; }
export function FormItem({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) { const id = React.useId(); return <FormItemContext.Provider value={{ id }}><div className={cn("space-y-2", className)} {...props} /></FormItemContext.Provider>; }
export function FormLabel({ className, ...props }: React.ComponentProps<typeof Label>) { const { error, formItemId } = useFormField(); return <Label className={cn(error && "text-destructive", className)} htmlFor={formItemId} {...props} />; }
export function FormControl({ ...props }: React.ComponentProps<typeof Slot>) { const { error, formItemId, formDescriptionId, formMessageId } = useFormField(); return <Slot id={formItemId} aria-describedby={error ? `${formDescriptionId} ${formMessageId}` : formDescriptionId} aria-invalid={!!error} {...props} />; }
export function FormDescription({ className, ...props }: React.HTMLAttributes<HTMLParagraphElement>) { const { formDescriptionId } = useFormField(); return <p id={formDescriptionId} className={cn("text-sm text-muted-foreground", className)} {...props} />; }
export function FormMessage({ className, children, ...props }: React.HTMLAttributes<HTMLParagraphElement>) { const { error, formMessageId } = useFormField(); const message = error?.message ?? children; if (!message) return null; return <p id={formMessageId} role="alert" className={cn("text-sm font-medium text-destructive", className)} {...props}>{message}</p>; }
export { Form };
