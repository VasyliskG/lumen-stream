// Checks the texts of the interface in src/i18n: every language has the same keys
// as Ukrainian, and every key is used somewhere in the pages.
import path from 'node:path';
import ts from 'typescript';

const root = path.resolve(import.meta.dirname, '..');
const { config } = ts.readConfigFile(path.join(root, 'tsconfig.app.json'), ts.sys.readFile);
const { fileNames, options } = ts.parseJsonConfigFileContent(config, ts.sys, root);
const program = ts.createProgram(fileNames, options);
const checker = program.getTypeChecker();

const inside = (folder) => (file) => file.fileName.startsWith(path.join(root, folder) + '/');
const files = program.getSourceFiles().filter(inside('src'));
const isMessages = inside('src/i18n');
const isMain = inside('src/i18n/uk');
const isPage = (file) =>
  !/\/src\/i18n\/(uk|en)\//.test(file.fileName) && !/\.test\.tsx?$/.test(file.fileName);
const place = (file, position) =>
  `${path.relative(root, file.fileName)}:${file.getLineAndCharacterOfPosition(position).line + 1}`;

const problems = [];

// A missing or an extra key does not match the type of the Ukrainian texts.
for (const file of files.filter(isMessages)) {
  for (const { start, messageText } of ts.getPreEmitDiagnostics(program, file)) {
    problems.push(
      `${place(file, start ?? 0)}: ${ts.flattenDiagnosticMessageText(messageText, '\n')}`,
    );
  }
}

const declarationOf = (name) => checker.getSymbolAtLocation(name)?.valueDeclaration;
const used = new Set();

function markAll(object) {
  for (const property of object.properties) {
    used.add(property);
    const value = property.initializer;
    if (value && ts.isObjectLiteralExpression(value)) markAll(value);
  }
}

function findUses(node) {
  if (ts.isPropertyAccessExpression(node)) {
    const key = declarationOf(node.name);
    if (key && ts.isPropertyAssignment(key) && isMain(key.getSourceFile())) {
      used.add(key);
      // labels[value] or Object.keys(labels): any text of the group may be shown.
      const isStep = ts.isPropertyAccessExpression(node.parent) && node.parent.expression === node;
      if (!isStep && ts.isObjectLiteralExpression(key.initializer)) markAll(key.initializer);
    }
  }
  ts.forEachChild(node, findUses);
}
for (const file of files) {
  if (isPage(file)) findUses(file);
}

let count = 0;
function findUnused(object) {
  for (const property of object.properties) {
    const value = property.initializer;
    if (value && ts.isObjectLiteralExpression(value)) {
      findUnused(value);
      continue;
    }
    count += 1;
    if (!used.has(property)) {
      const file = property.getSourceFile();
      problems.push(`${place(file, property.getStart())}: ${property.name.getText()} is not used`);
    }
  }
}
// index.ts only collects the sections, format.ts has no texts.
for (const file of files.filter(isMain)) {
  if (/\/(index|format)\.ts$/.test(file.fileName)) continue;
  for (const statement of file.statements) {
    if (!ts.isVariableStatement(statement)) continue;
    for (const { initializer } of statement.declarationList.declarations) {
      if (initializer && ts.isObjectLiteralExpression(initializer)) findUnused(initializer);
    }
  }
}
if (count === 0) problems.push('No texts found in src/i18n/uk');

for (const problem of problems) console.error(problem);
if (problems.length > 0) process.exit(1);
console.log(`${count} texts: all languages have the same keys, all keys are used`);
