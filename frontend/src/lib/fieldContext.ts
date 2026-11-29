import type { ComputedRef, InjectionKey } from "vue";

export interface FieldContext {
  id: string;
  describedBy: ComputedRef<string | undefined>;
  invalid: ComputedRef<boolean>;
}

export const FIELD_CTX: InjectionKey<FieldContext> = Symbol("AppFieldContext");
