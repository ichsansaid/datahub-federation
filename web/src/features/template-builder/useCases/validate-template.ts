import { TemplateNode } from "../domain/template.entity";
import { validateTemplate, ValidationError } from "../domain/template.validator";

export function validateTemplateUseCase(
  root: TemplateNode | null
): ValidationError[] {
  return validateTemplate(root);
}
