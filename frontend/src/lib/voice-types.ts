import type { ReadingValue } from './types';

/** One reading as sent to the API (ward.ObservationInput). */
export interface ObservationInputLike {
  field: string;
  value: ReadingValue;
  unit?: string;
}
