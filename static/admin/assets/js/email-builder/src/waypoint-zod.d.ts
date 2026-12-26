// Waypoint's declarations use Zod 3 generics. Map them to the Zod 4
// schemas the blocks construct at runtime until Waypoint supports Zod 4.
declare module 'waypoint-zod' {
  import type { z } from 'zod/v4';
  export * from 'zod/v4';

  export type AnyZodObject = z.ZodObject;
  export type ZodObject<S extends z.core.$ZodShape, Keys, Catchall, Output, Input> = z.ZodObject<S>;
  export type ZodArray<T extends z.ZodType, Cardinality> = z.ZodArray<T>;
  export type ZodDiscriminatedUnion<Key extends string, Options extends z.ZodType[]> = z.ZodDiscriminatedUnion<Options, Key>;
  export type ZodEnum<T extends string[]> = z.ZodEnum<{ [K in T[number]]: K }>;
  export type ZodEffects<T, Output, Input> = z.ZodType<Output, Input>;
}

declare module 'zod' {
  export * from 'zod/v4';
  export { default } from 'zod/v4';
  export * as z from 'waypoint-zod';
}

declare namespace Zod {
  type ZodError = import('zod/v4').ZodError;
}
