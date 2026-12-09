package dev.gowt.j2go.emit;

import dev.gowt.j2go.Names;
import dev.gowt.j2go.Natives;
import dev.gowt.j2go.Selectors;
import dev.gowt.j2go.TypeModel;
import org.eclipse.jdt.core.dom.*;

import java.util.*;

import static dev.gowt.j2go.emit.EmitUtil.ind;

/**
 * Recursive JDT-AST -> Go text emitter for the translated-set classes: facade + shared
 * per-compilation-unit state for the emit.* components, plus the thin cross-component
 * delegators (expr/stmt/block/...) that let those components avoid referencing each other
 * directly. See tooling/j2go/README.md "Source layout" for what each component owns.
 */
public class Emitter {

	public final TypeModel model;
	final Names names;
	final Natives natives;
	final Selectors selectors;
	public final List<String> unsupported = new ArrayList<>();
	// Helpers are package-level funcs: with a package profile each Go package needs its own copy.
	public final Set<String> generatedHelpers = new LinkedHashSet<>() {
		@Override public boolean add(String name) {
			return super.add(dev.gowt.j2go.Profile.isActive() ? currentGoPackage + ":" + name : name);
		}
	};

	Set<String> fileImports;
	List<String> fileHelperSource;
	final List<Integer> helperTags = new ArrayList<>(); // parallel to fileHelperSource: chunk index or -1 (base)
	// Declaration-aware output: each method is a span of the unit body text, so a large unit can
	// be planned into named part files (FilePlanner).
	private final List<ChunkSpan> methodChunks = new ArrayList<>();
	private int openChunkStart = -1;
	private int openChunkIndex = -1;
	// 0 = splitting off: without an explicit --part-target a unit keeps the legacy single file.
	public int partTargetLines = 0;
	public int partMaxLines = FilePlanner.DEFAULT_MAX_LINES;

	record ChunkSpan(String owner, String group, int start, int end) {}
	List<String> prelude;
	// func init() body: static-field assignments whose initializer needs prelude or calls something (see README).
	List<String> deferredStaticInits;
	// Parallel to deferredStaticInits: a label (field Go name or enclosing class) for the recover() diagnostic.
	List<String> deferredStaticInitLabels;
	// Go type name -> static {} bodies that wait for the first constructor call (ClassEmitter.LAZY_STATIC_BLOCKS).
	java.util.Map<String, List<String>> lazyStaticBlocks = new java.util.LinkedHashMap<>();
	int tempCounter;
	ITypeBinding currentReturnType; // declared Go return type of the method body being emitted, or null
	String currentJavaPackage; // this compilation unit's Java package, e.g. "org.eclipse.swt.widgets"
	String currentGoPackage; // GoTypes.goPackageOf: "cocoa", "swt" or an example package
	String currentClassGoTypeName; // enclosing class's own Go type name, e.g. "id" (see sanitizeIdent)
	TypeModel.ClassInfo currentClassInfo; // enclosing class, for super.method()'s field-path lookup
	// Non-null while emitting an anonymous class's method body (FunctionalEmitter): the Go
	// variable holding the anonymous instance, and its Java type, for `this`/inherited members.
	String anonThis;
	ITypeBinding anonType;
	int anonCounter; // per compilation unit, names <Class>Anon<N> struct types

	// try/catch escape scheme (README "try/catch/finally"): non-null while emitting a try/catch
	// body whose return/unlabeled break/continue must escape the recover() closure boundary.
	String currentEscapeReturnedFlag;
	String currentEscapeBrokeFlag;
	String currentEscapeContinuedFlag;
	String currentEscapeRetVar;
	// Loop/switch nesting since the current closure boundary - an unlabeled break/continue needs
	// the escape scheme above only when this is 0 (not already targeting a loop inside it).
	int loopSwitchDepth;

	private final ClassEmitter classEmitter;
	private final ConstructorEmitter constructorEmitter;
	private final NativeEmitter nativeEmitter;
	private final StatementEmitter statementEmitter;
	private final ControlFlowEmitter controlFlowEmitter;
	private final ExpressionEmitter expressionEmitter;
	private final InvocationEmitter invocationEmitter;
	private final JdkIntrinsics jdkIntrinsics;
	final TypeTestEmitter typeTestEmitter;
	private final NumericEmitter numericEmitter;
	private final FunctionalEmitter functionalEmitter;
	private final PackageQualifier packageQualifier;
	private final ReflectEmitter reflectEmitter;
	private final TestEmitter testEmitter;

	public Emitter(TypeModel model, Names names, Natives natives, Selectors selectors) {
		this.model = model;
		this.names = names;
		this.natives = natives;
		this.selectors = selectors;
		this.classEmitter = new ClassEmitter(this);
		this.constructorEmitter = new ConstructorEmitter(this);
		this.nativeEmitter = new NativeEmitter(this);
		this.statementEmitter = new StatementEmitter(this);
		this.controlFlowEmitter = new ControlFlowEmitter(this);
		this.expressionEmitter = new ExpressionEmitter(this);
		this.invocationEmitter = new InvocationEmitter(this);
		this.jdkIntrinsics = new JdkIntrinsics(this);
		this.typeTestEmitter = new TypeTestEmitter(this);
		this.numericEmitter = new NumericEmitter(this);
		this.functionalEmitter = new FunctionalEmitter(this);
		this.packageQualifier = new PackageQualifier(this);
		this.reflectEmitter = new ReflectEmitter(this);
		this.testEmitter = new TestEmitter(this);
	}

	public record EmitResult(String body, Set<String> imports, String helpers, List<OutputModel.OutputFile> files) {}
	public boolean separateHelpers; // non-reference platform run: a shared file's helpers come out separately

	/** Start recording a method chunk: everything appended to {@code out} until endChunk becomes
	 *  the chunk's text. */
	void beginChunk(String group, StringBuilder out) {
		openChunkStart = out.length();
		openChunkIndex = methodChunks.size();
	}

	void endChunk(String owner, String group, StringBuilder out) {
		methodChunks.add(new ChunkSpan(owner, group, openChunkStart, out.length()));
		openChunkStart = -1;
		openChunkIndex = -1;
	}

	/** A package-level helper func; tagged with the open chunk so splitting attaches it to a
	 *  valid owner (anonymous struct types and cascade helpers move with the method that
	 *  generated them), or to the base file outside one. */
	public void addFileHelper(String text) {
		fileHelperSource.add(text);
		helperTags.add(openChunkIndex);
	}

	/** The opt-in cgo backend's registry file (build tag gowtcgo) for this unit's lazy natives,
	 *  or null when the unit has none (see NativeEmitter.cgoFileText). */
	public String cgoCompanionFile() {
		return nativeEmitter.cgoFileText(currentGoPackage);
	}

	/** win32's typed C wrappers (<unit>_cgo.go, build tag windows && gowtcgo && cgo), or null
	 *  when the unit declares no DLL natives (see WinNativeEmitter). */
	public String winCgoCompanionFile() {
		return nativeEmitter.winCgoFileText(currentGoPackage);
	}

	/** win32's default-backend native wrappers (<unit>_native.go), or null when the unit
	 *  declares no DLL natives (see WinNativeEmitter). */
	public String winNativeCompanionFile() {
		if (!nativeEmitter.winHasNatives()) return null;
		StringBuilder f = new StringBuilder();
		f.append("// Code generated by j2go. DO NOT EDIT.\n");
		f.append("//go:build windows && (!gowtcgo || !cgo)\n\n");
		f.append("package ").append(currentGoPackage).append("\n\n");
		if (!nativeEmitter.winNativeImports().isEmpty()) {
			f.append("import (\n");
			for (String imp : nativeEmitter.winNativeImports()) f.append('\t').append('"').append(imp).append("\"\n");
			f.append(")\n\n");
		}
		f.append(nativeEmitter.winNativeFileBody());
		return f.toString();
	}

	public EmitResult emitCompilationUnit(CompilationUnit cu) {
		currentJavaPackage = cu.getPackage().getName().getFullyQualifiedName();
		currentGoPackage = dev.gowt.j2go.GoTypes.goPackageOf(currentJavaPackage, ((AbstractTypeDeclaration) cu.types().get(0)).getName().getIdentifier());
		fileImports = new LinkedHashSet<>();
		fileHelperSource = new ArrayList<>();
		helperTags.clear();
		methodChunks.clear();
		nativeEmitter.clearCgoNatives();
		deferredStaticInits = new ArrayList<>();
		deferredStaticInitLabels = new ArrayList<>();
		lazyStaticBlocks.clear();
		anonCounter = 0;
		StringBuilder out = new StringBuilder();
		for (Object t : cu.types()) {
			classEmitter.emitTopLevelClass((AbstractTypeDeclaration) t, out);
		}
		lazyStaticBlocks.forEach((type, bodies) -> {
			String once = Names.decapitalize(type) + "StaticOnce";
			fileImports.add("sync");
			out.append("var ").append(once).append(" sync.Once\n\nfunc ").append(Names.decapitalize(type)).append("Static() {\n\t").append(once).append(".Do(func() {\n");
			bodies.forEach(out::append);
			out.append("\t})\n}\n\n");
		});
		String initText = "";
		if (!deferredStaticInits.isEmpty()) {
			fileImports.add("os");
			fileImports.add("fmt");
			initText = EmitUtil.deferredInitFunc(deferredStaticInits, deferredStaticInitLabels);
		}
		String body = out.toString(); // types, fields, inits and the method chunks, in emission order
		int totalLines = lineCount(body) + lineCount(initText);
		for (String h : fileHelperSource) totalLines += lineCount(h);
		// Small units (and shared files on non-reference runs) keep the legacy single-file layout
		// byte-identical; large ones are planned into a base file plus named method parts.
		if (partTargetLines <= 0 || separateHelpers || methodChunks.isEmpty() || totalLines <= partTargetLines) {
			StringBuilder full = new StringBuilder(body);
			StringBuilder helpers = new StringBuilder();
			for (int i = 0; i < fileHelperSource.size(); i++) {
				String h = fileHelperSource.get(i);
				if (!separateHelpers) full.append(h);
				else if (!h.startsWith("// j2go: anonymous")) helpers.append(h);
			}
			full.append(initText);
			String text = full.toString();
			// Type mapping records imports as a side effect even where the mapped text is only
			// compared, never emitted - keep just the imports the body actually references.
			Set<String> imps = new LinkedHashSet<>(fileImports);
			imps.removeIf(imp -> !text.contains(imp.substring(imp.lastIndexOf('/') + 1) + "."));
			return new EmitResult(text, imps, helpers.toString(), List.of());
		}
		return splitResult(body, initText);
	}

	// Assemble the declaration-aware layout: chunk spans are lifted out of the body text (no
	// re-parsing of generated Go), helpers follow the chunk that generated them, and every output
	// file keeps just the imports its own text references.
	private EmitResult splitResult(String body, String initText) {
		List<OutputModel.Chunk> chunks = new ArrayList<>();
		StringBuilder base = new StringBuilder();
		int pos = 0;
		for (ChunkSpan span : methodChunks) {
			base.append(body, pos, span.start());
			pos = span.end();
			chunks.add(new OutputModel.Chunk(span.owner(), span.group(), body.substring(span.start(), span.end())));
		}
		base.append(body, pos, body.length());
		for (int i = 0; i < fileHelperSource.size(); i++) {
			int tag = helperTags.get(i);
			if (tag >= 0) chunks.get(tag).text.append(fileHelperSource.get(i));
			else base.append(fileHelperSource.get(i));
		}
		base.append(initText);
		List<OutputModel.OutputFile> files = new ArrayList<>();
		String baseText = base.toString();
		Set<String> baseImports = referencedImports(fileImports, baseText);
		files.add(new OutputModel.OutputFile("", baseText, baseImports));
		for (OutputModel.Part part : FilePlanner.plan(chunks, partTargetLines, partMaxLines)) {
			String text = part.body();
			files.add(new OutputModel.OutputFile(part.suffix, text, referencedImports(fileImports, text)));
		}
		return new EmitResult(baseText, baseImports, "", files);
	}

	// Per-output-file imports. The single-file layout keeps an import when its package name
	// appears anywhere (text.contains(pkg + ".")); on per-part imports that misfires when an
	// identifier merely ends in the package name - CaretPos.addr() keeps "os". A reference
	// counts only with an identifier boundary before the package name; real selectors
	// (os.Getenv, fmt.Fprintln(os.Stderr, ...)) still match. Matches inside string/rune/raw
	// literals and comments do not count either: "org.eclipse.swt." as a property name is not
	// a use of package swt, and a part that keeps the import for only such a literal fails to
	// compile with an unused import. The legacy unsplit path keeps the old substring check,
	// so single-file output stays byte-identical.
	static Set<String> referencedImports(Set<String> imports, String text) {
		Set<String> imps = new LinkedHashSet<>(imports);
		imps.removeIf(imp -> !referencesPackage(text, imp.substring(imp.lastIndexOf('/') + 1)));
		return imps;
	}

	static boolean referencesPackage(String text, String pkg) {
		String boundary = "(?<![A-Za-z0-9_$])" + java.util.regex.Pattern.quote(pkg) + "\\.";
		return java.util.regex.Pattern.compile(boundary).matcher(maskLiteralsAndComments(text)).find();
	}

	/** The text with the contents of "..." / '...' / `...` literals and // and /* comments
	 *  replaced by spaces (newlines kept): a package reference can only be real code. */
	static String maskLiteralsAndComments(String text) {
		StringBuilder b = new StringBuilder(text.length());
		int i = 0, n = text.length();
		while (i < n) {
			char c = text.charAt(i);
			if (c == '/' && i + 1 < n && text.charAt(i + 1) == '/') {
				while (i < n && text.charAt(i) != '\n') { b.append(' '); i++; }
				continue;
			}
			if (c == '/' && i + 1 < n && text.charAt(i + 1) == '*') {
				b.append("  "); i += 2;
				while (i < n) {
					if (text.charAt(i) == '*' && i + 1 < n && text.charAt(i + 1) == '/') { b.append("  "); i += 2; break; }
					b.append(text.charAt(i) == '\n' ? '\n' : ' ');
					i++;
				}
				continue;
			}
			if (c == '"' || c == '\'' || c == '`') {
				char quote = c;
				b.append(' '); i++;
				while (i < n) {
					char d = text.charAt(i);
					if (d == '\n' && quote != '`') break; // unterminated: leave the rest of the line to the code scanner
					b.append(d == '\n' ? '\n' : ' ');
					i++;
					if (d == '\\' && quote != '`' && i < n) { b.append(' '); i++; continue; }
					if (d == quote) break;
				}
				continue;
			}
			b.append(c);
			i++;
		}
		return b.toString();
	}

	private static int lineCount(String s) {
		int n = 1;
		for (int i = 0; i < s.length(); i++) if (s.charAt(i) == '\n') n++;
		return n;
	}

	// ---------------------------------------------------------------- cross-component delegators
	//
	// Components call each other only through these, never by holding a direct reference to one
	// another - keeps each component file free to be read (and changed) on its own.

	String expr(Expression e) {
		return expressionEmitter.emitExpr(e);
	}

	String exprInto(Expression e, StringBuilder b, int indent) {
		return statementEmitter.emitExprInto(e, b, indent);
	}

	String stmt(Statement s, int indent) {
		return statementEmitter.emitStatement(s, indent);
	}

	String block(Block b, int indent) {
		return statementEmitter.emitBlockBody(b, indent);
	}

	String returnOrEscape(int indent, String exprTextOrNull) {
		return statementEmitter.returnOrEscape(indent, exprTextOrNull);
	}

	String breakOrEscape(int indent) {
		return statementEmitter.breakOrEscape(indent);
	}

	String continueOrEscape(int indent) {
		return statementEmitter.continueOrEscape(indent);
	}

	String emitSwitchStatement(SwitchStatement sw, int indent) {
		return controlFlowEmitter.emitSwitchStatement(sw, indent);
	}

	String emitSwitchExpressionAssign(String targetLhs, SwitchExpression se, int indent) {
		return controlFlowEmitter.emitSwitchExpressionAssign(targetLhs, se, indent);
	}

	String emitThrow(ThrowStatement ts, int indent) {
		return controlFlowEmitter.emitThrow(ts, indent);
	}

	String emitTry(TryStatement ts, int indent) {
		return controlFlowEmitter.emitTry(ts, indent);
	}

	String emitSynchronized(SynchronizedStatement ss, int indent) {
		return controlFlowEmitter.emitSynchronized(ss, indent);
	}

	String emitLambda(LambdaExpression le) {
		return functionalEmitter.emitLambda(le);
	}

	String emitCreationReference(CreationReference cr) {
		return functionalEmitter.emitCreationReference(cr);
	}

	String emitMethodReference(ExpressionMethodReference emr) {
		return functionalEmitter.emitMethodReference(emr);
	}

	String localClassCallback(ITypeBinding cls, String name, int n, ASTNode at) {
		return functionalEmitter.localClassCallback(cls, name, n, at);
	}

	String emitAnonymous(ClassInstanceCreation cic) {
		return functionalEmitter.emitAnonymous(cic);
	}

	String emitCast(CastExpression ce) {
		return typeTestEmitter.emitCast(ce);
	}

	String emitPlainInstanceof(InstanceofExpression ioe) {
		return typeTestEmitter.emitPlainInstanceof(ioe);
	}

	String emitPatternInstanceof(PatternInstanceofExpression pie) {
		return typeTestEmitter.emitPatternInstanceof(pie);
	}

	String ensureCascadeHelper(TypeModel.ClassInfo root, TypeModel.ClassInfo target) {
		return typeTestEmitter.ensureCascadeHelper(root, target);
	}

	String emitMethodInvocation(MethodInvocation mi) {
		return invocationEmitter.emitMethodInvocation(mi);
	}

	String emitNew(ClassInstanceCreation cic) {
		return invocationEmitter.emitNew(cic);
	}

	List<String> buildArgs(List<?> javaArgs, IMethodBinding mb) {
		return invocationEmitter.buildArgs(javaArgs, mb);
	}

	String adaptArg(Expression a, IMethodBinding mb, int i) {
		return invocationEmitter.adaptArg(a, mb, i);
	}

	String tryIntrinsic(MethodInvocation mi, IMethodBinding mb) {
		String junit = testEmitter.junitCall(mi, mb);
		return junit != null ? junit : jdkIntrinsics.tryIntrinsic(mi, mb);
	}

	String testRegistration(TypeDeclaration td, TypeModel.ClassInfo ci) { return testEmitter.registration(td, ci); }

	String rawFunc(Expression e) { return functionalEmitter.rawFunc(e); }
	String anonMethodField(IMethodBinding mb, ITypeBinding anonType) { return functionalEmitter.anonMethodField(mb, anonType); }

	/** recv.method(args) as an ordinary call would dispatch it (through impl when overridden). */
	String instanceCall(String recv, IMethodBinding mb, List<String> args) {
		return invocationEmitter.callText(recv, mb, model.lookup(mb.getDeclaringClass()), args);
	}

	void emitStaticNativeMethod(MethodDeclaration md, TypeModel.ClassInfo ci, StringBuilder out) {
		nativeEmitter.emitStaticNativeMethod(md, ci, out);
	}

	void emitUnsupportedNative(MethodDeclaration md, TypeModel.ClassInfo ci, StringBuilder out) {
		nativeEmitter.emitUnsupportedNative(md, ci, out);
	}

	TypeModel.ClassInfo structParamTarget(ITypeBinding t) {
		return nativeEmitter.structParamTarget(t);
	}

	String emitSuperMethodInvocation(SuperMethodInvocation smi) {
		return constructorEmitter.emitSuperMethodInvocation(smi);
	}

	void emitConstructor(MethodDeclaration md, TypeModel.ClassInfo ci, AbstractTypeDeclaration td, StringBuilder out) {
		constructorEmitter.emitConstructor(md, ci, td, out);
	}

	void emitImplicitConstructor(TypeModel.ClassInfo ci, AbstractTypeDeclaration td, StringBuilder out) {
		constructorEmitter.emitImplicitConstructor(ci, td, out);
	}

	String staticMethodGoName(IMethodBinding mb, TypeModel.ClassInfo ci) {
		return classEmitter.staticMethodGoName(mb, ci);
	}

	String fieldGoName(IVariableBinding vb) {
		return expressionEmitter.fieldGoName(vb);
	}

	String selectorStringOf(QualifiedName qn) {
		return expressionEmitter.selectorStringOf(qn);
	}

	boolean containsCall(Expression e) {
		return expressionEmitter.containsCall(e);
	}

	String panicClosure(Expression e, String message) {
		return expressionEmitter.panicClosure(e, message);
	}

	String panicClosureTyped(String goType, String message) {
		return expressionEmitter.panicClosureTyped(goType, message);
	}

	String unsignedShift(String operand, ITypeBinding type, String count) {
		return numericEmitter.unsignedShift(operand, type, count);
	}

	String adaptNumeric(String text, ITypeBinding from, ITypeBinding to) {
		return numericEmitter.adaptNumeric(text, from, to);
	}

	String upcastObject(String text, ITypeBinding from, ITypeBinding to) {
		return numericEmitter.upcastObject(text, from, to);
	}

	String zeroValue(ITypeBinding t) {
		return numericEmitter.zeroValue(t);
	}

	String emitInfix(InfixExpression ie) {
		return numericEmitter.emitInfix(ie);
	}

	boolean hasSideEffect(Expression e) {
		return numericEmitter.hasSideEffect(e);
	}

	String booleanCompoundOp(Assignment a, String lhs, String rhs) {
		return statementEmitter.booleanCompoundOp(a, lhs, rhs);
	}

	String asBlock(Statement s, int indent) { return statementEmitter.emitAsBlock(s, indent); }

	String compoundAssign(Assignment a, String lhs, String rhs) { return statementEmitter.compoundAssign(a, lhs, rhs); }

	String ctorGoName(IMethodBinding ctor, String prefix) {
		return constructorEmitter.ctorGoName(ctor, prefix);
	}

	// ---------------------------------------------------------------- function-body state

	/** Per-function emission state a nested Go func literal (lambda/anonymous method) must not
	 * inherit from the enclosing method: return type, try/catch escape flags, loop depth. */
	record BodyState(ITypeBinding returnType, String returned, String broke, String continued, String retVar, int depth) {}

	BodyState enterFunctionBody(ITypeBinding returnType) {
		BodyState s = new BodyState(currentReturnType, currentEscapeReturnedFlag, currentEscapeBrokeFlag,
				currentEscapeContinuedFlag, currentEscapeRetVar, loopSwitchDepth);
		currentReturnType = returnType;
		currentEscapeReturnedFlag = currentEscapeBrokeFlag = currentEscapeContinuedFlag = currentEscapeRetVar = null;
		loopSwitchDepth = 0;
		return s;
	}

	void exitFunctionBody(BodyState s) {
		currentReturnType = s.returnType();
		currentEscapeReturnedFlag = s.returned();
		currentEscapeBrokeFlag = s.broke();
		currentEscapeContinuedFlag = s.continued();
		currentEscapeRetVar = s.retVar();
		loopSwitchDepth = s.depth();
	}

	/** Receiver for an unqualified member access: the anonymous instance when the member is
	 * inherited by the anonymous class but not by the enclosing class, else "this". */
	String implicitThis(ITypeBinding declaringClass) {
		if (declaringClass == null) return "this";
		boolean outerHasIt = currentClassInfo != null && currentClassInfo.binding.isSubTypeCompatible(declaringClass.getErasure());
		if (anonThis != null && !outerHasIt && anonType.getErasure().isSubTypeCompatible(declaringClass.getErasure())) return anonThis;
		// An inner (non-static member) class reaches its enclosing instance's members via this_0.
		if (!outerHasIt && currentClassInfo != null && EmitUtil.isInnerClass(currentClassInfo.binding)) return "this." + EmitUtil.OUTER_FIELD;
		return "this";
	}

	String defaultForwarders(ITypeBinding type, String goRecvType) {
		return classEmitter.defaultForwarders(type, goRecvType);
	}

	// ---------------------------------------------------------------- shared utilities
	//
	// Cross-cutting helpers bound to this facade's own per-compilation-unit state
	// (currentClassGoTypeName, fileImports) rather than owned by a single component.

	// A Java local named "string" (common in toString() methods) legally shadows Go's builtin
	// string type for the rest of the function, breaking a later `func() string {...}` closure.
	// "browser" is the Go package of org.eclipse.swt.browser: a local named like it hides the package for the rest of the function.
	private static final Set<String> GO_BUILTIN_TYPE_NAMES = Set.of(
			"string", "error", "any", "byte", "rune", "bool", "copy", "browser");

	// A Go keyword/builtin type name, or a name that shadows the enclosing class's own Go type
	// (id.java's `id(id id)` ctor: param "id" would hide the type "id" for &id{} in its body).
	String sanitizeIdent(String javaName) {
		if (EmitUtil.GO_KEYWORDS.contains(javaName) || GO_BUILTIN_TYPE_NAMES.contains(javaName)) return javaName + "_";
		if (javaName.equals(currentClassGoTypeName)) return javaName + "_";
		return javaName;
	}

	String paramList(IMethodBinding mb, MethodDeclaration mdOrNull) {
		ITypeBinding[] types = mb.getParameterTypes();
		List<String> names_ = new ArrayList<>();
		if (mdOrNull != null) {
			for (Object p : mdOrNull.parameters()) {
				names_.add(((SingleVariableDeclaration) p).getName().getIdentifier());
			}
		}
		List<String> parts = new ArrayList<>();
		for (int i = 0; i < types.length; i++) {
			String n = i < names_.size() ? sanitizeIdent(names_.get(i)) : "a" + i;
			parts.add(n + " " + (model.mutatedParams.isMutated(mb, i) ? "*" : "") + dev.gowt.j2go.GoTypes.map(types[i], this));
		}
		return String.join(", ", parts);
	}

	String argNames(MethodDeclaration md) {
		List<String> n = new ArrayList<>();
		for (Object p : md.parameters()) n.add(sanitizeIdent(((SingleVariableDeclaration) p).getName().getIdentifier()));
		return String.join(", ", n);
	}

	String retType(IMethodBinding mb) {
		String t = dev.gowt.j2go.GoTypes.map(mb.getReturnType(), this);
		return t.isEmpty() ? "" : t;
	}

	/** Adds the import a manual (jrt.*) type's Go spelling needs, if any. */
	public void addManualImport(String manualQualifiedName) {
		String imp = dev.gowt.j2go.Manual.importPath(manualQualifiedName);
		if (imp != null) fileImports.add(imp);
	}

	/** ".impl" in-package, ".Impl()" cross-package (id_manual.go's accessor - the field itself
	 * is unexported). */
	String implAccess(TypeModel.ClassInfo rootCi) {
		return rootCi.goPackage.equals(currentGoPackage) ? ".impl" : ".Impl()";
	}

	// ---------------------------------------------------------------- cross-package qualification
	// (PackageQualifier: package prefix + import, the lowercase-alias rule, the layering guard)

	public String qualifiedTypeName(TypeModel.ClassInfo ci) {
		return packageQualifier.qualify(ci.goTypeName, ci);
	}

	String qualifiedFuncPrefix(TypeModel.ClassInfo ci) {
		return packageQualifier.qualify(ci.goFuncPrefix, ci);
	}

	String qualify(String bareIdent, TypeModel.ClassInfo ci) {
		return packageQualifier.qualify(bareIdent, ci);
	}

	void registerReflectStatic(TypeModel.ClassInfo ci, IMethodBinding mb, String javaName, String goName) {
		reflectEmitter.registerReflectStatic(ci, mb, javaName, goName);
	}

	void registerReflectMethod(TypeModel.ClassInfo ci, IMethodBinding mb, String javaName, String goName, boolean widen) {
		reflectEmitter.registerReflectMethod(ci, mb, javaName, goName, widen);
	}

	/** Package swtreflect's Go source, or null if this run registered nothing (see ReflectEmitter). */
	public String reflectRegistryFile() {
		return reflectEmitter.registryFile();
	}

	public String qualifyManual(String goType, ITypeBinding t) { return packageQualifier.qualifyManual(goType, t); }

	// Generic methods have no Go spelling of their own: a round that emits them erased maps every
	// type variable to any (see GoTypes.map) and casts the result back at the call site (ErasedGenerics).
	// The SWT port keeps them skipped - the few it needs (Display.SyncCall) are hand-written - while the
	// JFace resource managers are generic all the way down (allocate/create/destroy/find) and need them.
	public boolean emitsErasedGenerics(ITypeBinding declaring) {
		return dev.gowt.j2go.GoTypes.platform == dev.gowt.j2go.Platform.WIN32
				|| (declaring != null && declaring.getErasure().getQualifiedName().startsWith("org.eclipse.jface."));
	}

	// Tests reference API that may not be ported: such a type degrades to any instead of aborting.
	public boolean degradesUnresolvedTypes() { return "swttests".equals(currentGoPackage) || "jfacetests".equals(currentGoPackage); }

	public void checkNoForeignPackageLeak(String qualifiedJavaTypeName) {
		packageQualifier.checkNoForeignPackageLeak(qualifiedJavaTypeName);
	}

	String exprStatement(Expression e, int indent) {
		return statementEmitter.emitExpressionAsStatement(e, indent);
	}
}
