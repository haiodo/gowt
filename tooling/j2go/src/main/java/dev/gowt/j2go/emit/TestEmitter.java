package dev.gowt.j2go.emit;

import dev.gowt.j2go.GoTypes;
import dev.gowt.j2go.Names;
import dev.gowt.j2go.TypeModel;
import org.eclipse.jdt.core.dom.*;

import java.util.*;

/** JUnit 5 -> internal/junit: Assertions calls and a per-class junit.Register(...) registry, with
 * platform and environment conditions evaluated by the generated test registry. */
final class TestEmitter {

	private static final String JUNIT_IMPORT = dev.gowt.j2go.Manual.JUNIT_IMPORT;
	private static final String API = "org.junit.jupiter.api.";
	private static final String COND = "org.junit.jupiter.api.condition.";
	private static final String PARAMS = "org.junit.jupiter.params.";
	// Annotations a test method may carry without being skipped as an unsupported shape.
	private static final Set<String> KNOWN = Set.of(API + "Test", PARAMS + "ParameterizedTest", PARAMS + "provider.ValueSource",
			PARAMS + "provider.MethodSource", API + "Tag", API + "Tags", API + "Disabled", COND + "DisabledOnOs", COND + "EnabledOnOs",
			COND + "DisabledIfEnvironmentVariable", COND + "DisabledIfSystemProperty", API + "Timeout", API + "Order",
			API + "DisplayName");

	// Tests upstream does not run: AllWidgetTests (swt) comments out Test_org_eclipse_swt_widgets_CoolItem ("Failing test"), the jface
	// AllWidgetTests does not select TestUnitDateTimeFactory. Only the methods that fail here are skipped, the rest of the class runs.
	private static final String COOLITEM_CLASS = "org.eclipse.swt.tests.junit.Test_org_eclipse_swt_widgets_CoolItem";
	private static final String COOLITEM_REASON = "upstream disables the class in AllWidgetTests.java (\"Failing test\")";
	private static final Map<String, String> NOT_RUN_UPSTREAM = Map.of(
			COOLITEM_CLASS + "#test_getBounds", COOLITEM_REASON,
			COOLITEM_CLASS + "#test_getPreferredSize", COOLITEM_REASON,
			COOLITEM_CLASS + "#test_setControlLorg_eclipse_swt_widgets_Control", COOLITEM_REASON,
			COOLITEM_CLASS + "#test_setSizeII", COOLITEM_REASON,
			"org.eclipse.jface.tests.widgets.TestUnitDateTimeFactory#createDateTimeWithAllProperties",
			"not in the jface AllWidgetTests suite: onSelect and onDefaultSelect both call DateTime.addSelectionListener, which hooks Selection and DefaultSelection, so each has 2 listeners where the test expects 1 (same in gtk, cocoa and win32 DateTime.java)");

	// Tests upstream skips for reasons this port does not have. The cross-application peer here is a Go process sharing the
	// clipboard (tests/clipboardpeer), not a Swing JVM handing over AWT DataFlavors over RMI, so the AWT-only file list and the
	// deprecated mac transfer types the reasons name do not exist; the rest are the focus and rendering bugs the reasons name
	// (381668, 536564, 536588, issue 722) of the Java Cocoa binding. Each one was run on macOS and passes there, so upstream's
	// own platform conditions are dropped for it. Two forms of skip are handled: a registry annotation, dropped in skipReason,
	// and a platform assumption at the top of the translated body, emitted as a call that never skips (junitCall).
	private static final String JUNIT_TEST_PKG = "org.eclipse.swt.tests.junit.";
	private static final Set<String> RUN_DESPITE_UPSTREAM = Set.of(
			// @DisabledOnOs(windows, mac): AWT's DataFlavor.javaFileListFlavor is what the Swing peer puts on the clipboard there.
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_dnd_FileTransfer#test_nativeToJava",
			// @DisabledOnOs(mac): the Swing peer's getMyTypeContents.
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_dnd_ByteArrayTransfer#test_javaToNative",
			// @DisabledOnOs(mac) on the class: mac's deprecated URLTransfer type. test_isSupportedType is not listed, it fails here.
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_dnd_URLTransfer#test_Validate",
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_dnd_URLTransfer#test_internalClone",
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_dnd_URLTransfer#test_javaToNative",
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_dnd_URLTransfer#test_nativeToJava",
			// @Disabled: focus on the upstream build machines.
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_widgets_Button#test_Bug381668",
			// @DisabledOnOs(mac), Bug 536564.
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_widgets_Display#test_getActiveShell",
			// assumeTrue(SwtTestUtil.isWindows): on-demand image creation.
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_graphics_Image#test_imageDataIsCached",
			// assumeFalse(SwtTestUtil.isCocoa): Bug 536588, rendering and clipboard.
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_custom_StyledText#test_GlyphMetricsOnTab_Bug549110",
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_custom_StyledText#test_bug551335_lostStyles",
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_custom_StyledText#test_clipboardCarryover",
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_custom_StyledText#test_lineStyleListener_invalidStyles_render",
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_custom_StyledText#test_lineStyleListener_styles_render",
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_custom_StyledText#test_lineStyleListener_stylesAndRanges_render",
			// assumeFalse(SwtTestUtil.isCocoa): issue 722, navigation to a local file and to a local server.
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_browser_Browser#test_setUrl_local",
			JUNIT_TEST_PKG + "Test_org_eclipse_swt_browser_Browser#test_setUrl_remote");

	private final Emitter emitter;

	TestEmitter(Emitter emitter) {
		this.emitter = emitter;
	}

	// ---------------------------------------------------------------- Assertions / Assumptions

	/** junit.AssertX(...) for an Assertions/Assumptions call, or null for any other method. */
	String junitCall(MethodInvocation mi, IMethodBinding mb) {
		String q = mb.getDeclaringClass().getErasure().getQualifiedName();
		// Arguments.of(a, b): one element of a @MethodSource stream is a list of the test's arguments.
		if (q.equals(PARAMS + "provider.Arguments") && mb.getName().equals("of")) {
			emitter.fileImports.add(dev.gowt.j2go.Manual.JRT_IMPORT);
			List<String> elems = new ArrayList<>();
			for (Object a : mi.arguments()) elems.add(emitter.expr((Expression) a));
			return "jrt.ListOf(" + String.join(", ", elems) + ")";
		}
		if (!q.equals(API + "Assertions") && !q.equals(API + "Assumptions")) return null;
		emitter.fileImports.add(JUNIT_IMPORT);
		String name = Names.capitalize(mb.getName());
		ITypeBinding[] pt = mb.getParameterTypes();
		List<?> args = mi.arguments();
		int first = 0;
		String typeArg = "";
		// assertThrows(X.class, ...)/assertInstanceOf(X.class, ...): the class becomes the Go type argument.
		if (pt.length > 0 && pt[0].getErasure().getQualifiedName().equals("java.lang.Class")) {
			typeArg = "[" + GoTypes.map(mb.getReturnType(), emitter) + "]";
			first = 1;
		}
		boolean delta = pt.length >= 3 && pt[2].isPrimitive() && (pt[2].getName().equals("double") || pt[2].getName().equals("float"));
		if (delta && (name.equals("AssertEquals") || name.equals("AssertNotEquals") || name.equals("AssertArrayEquals"))) name += "Delta";
		List<String> out = new ArrayList<>();
		for (int i = first; i < args.size(); i++) {
			Expression a = (Expression) args.get(i);
			String fn = emitter.rawFunc(a);
			boolean varargSlot = mb.isVarargs() && i >= pt.length - 1;
			out.add(fn != null ? fn : varargSlot ? emitter.expr(a) : typedArg(emitter.adaptArg(a, mb, i), pt[i], a.resolveTypeBinding()));
		}
		// A platform assumption at the top of a test RUN_DESPITE_UPSTREAM lists guards it against a failure this port does not
		// have: emit the condition that never skips, so the message still sits next to the code it explains.
		if (q.equals(API + "Assumptions") && first == 0 && !out.isEmpty() && pt.length > 0 && pt[0].isPrimitive()
				&& pt[0].getName().equals("boolean") && (name.equals("AssumeTrue") || name.equals("AssumeFalse"))
				&& runsDespiteUpstream(mi)) {
			out.set(0, name.equals("AssumeTrue") ? "true" : "false");
		}
		return "junit." + name + typeArg + "(" + String.join(", ", out) + ")";
	}

	/** Whether the innermost method around this call is one RUN_DESPITE_UPSTREAM lists, as class#method. */
	private static boolean runsDespiteUpstream(ASTNode call) {
		for (ASTNode n = call.getParent(); n != null; n = n.getParent()) {
			if (!(n instanceof MethodDeclaration md)) continue;
			for (ASTNode t = md.getParent(); t != null; t = t.getParent()) {
				if (t instanceof AbstractTypeDeclaration td) {
					return RUN_DESPITE_UPSTREAM.contains(td.resolveBinding().getErasure().getQualifiedName() + "#" + md.getName().getIdentifier());
				}
			}
			return false;
		}
		return false;
	}

	/** The shim takes any: an untyped Go constant would arrive as int/float64, not Java's int32/float32. */
	private String typedArg(String text, ITypeBinding param, ITypeBinding arg) {
		ITypeBinding t = param.isPrimitive() ? param : arg != null && arg.isPrimitive() ? arg : null;
		if (t == null || t.getName().equals("boolean")) return text;
		return GoTypes.map(t, emitter) + "(" + text + ")";
	}

	// ---------------------------------------------------------------- test registry

	/** func init() { junit.Register(...) } for a concrete class with tests, else "". */
	String registration(TypeDeclaration td, TypeModel.ClassInfo ci) {
		ITypeBinding cls = td.resolveBinding();
		if (!emitter.degradesUnresolvedTypes() || Modifier.isAbstract(cls.getModifiers()) || cls.isMember()) return "";
		List<IMethodBinding> methods = effectiveMethods(cls);
		List<String> tests = new ArrayList<>();
		List<String> beforeEach = new ArrayList<>(), afterEach = new ArrayList<>(), beforeAll = new ArrayList<>(), afterAll = new ArrayList<>();
		String recv = "t.(*" + ci.goTypeName + ")";
		for (IMethodBinding mb : orderTests(cls, methods)) {
			Set<String> anns = annotationNames(mb.getAnnotations());
			String call = Modifier.isStatic(mb.getModifiers())
					? emitter.staticMethodGoName(mb, emitter.model.lookup(mb.getDeclaringClass())) + "()"
					: emitter.instanceCall(recv, mb, nilArgs(mb));
			if (anns.contains(API + "BeforeEach")) beforeEach.add("func(t any) { " + call + " }");
			if (anns.contains(API + "AfterEach")) afterEach.add(0, "func(t any) { " + call + " }");
			if (anns.contains(API + "BeforeAll")) beforeAll.add("func() { " + call + " }");
			if (anns.contains(API + "AfterAll")) afterAll.add(0, "func() { " + call + " }");
			if (anns.contains(API + "Test") || anns.contains(PARAMS + "ParameterizedTest")) tests.addAll(testEntries(cls, mb, anns, recv));
		}
		if (tests.isEmpty()) return "";
		emitter.fileImports.add(JUNIT_IMPORT);
		tempDirFields(cls, recv, beforeAll, afterAll, beforeEach, afterEach);
		boolean dynamic = tests.stream().anyMatch(t -> t.startsWith(LOOP));
		StringBuilder b = new StringBuilder("func init() {\n");
		if (dynamic) {
			// A @MethodSource list is known only at run time: the entries are appended in declaration order.
			b.append("\tvar tests []junit.Test\n");
			for (String t : tests) {
				if (t.startsWith(LOOP)) b.append("\t").append(t.substring(LOOP.length())).append("\n");
				else b.append("\ttests = append(tests, junit.Test").append(t).append(")\n");
			}
		}
		b.append("\tjunit.Register(&junit.Class{\n");
		b.append("\t\tName: \"").append(cls.getName()).append("\",\n");
		b.append("\t\tNew: func() any { return ").append(constructor(cls, ci)).append("() },\n");
		appendList(b, "BeforeAll", "func()", beforeAll);
		appendList(b, "AfterAll", "func()", afterAll);
		appendList(b, "BeforeEach", "func(any)", beforeEach);
		appendList(b, "AfterEach", "func(any)", afterEach);
		if (dynamic) {
			b.append("\t\tTests: tests,\n\t})\n}\n\n");
		} else {
			b.append("\t\tTests: []junit.Test{\n");
			for (String t : tests) b.append("\t\t\t").append(t).append(",\n");
			b.append("\t\t},\n\t})\n}\n\n");
		}
		return b.toString();
	}

	/** @TempDir fields: a fresh directory per class (static) or per test (instance), removed afterwards. */
	private void tempDirFields(ITypeBinding cls, String recv, List<String> beforeAll, List<String> afterAll,
			List<String> beforeEach, List<String> afterEach) {
		for (ITypeBinding t = cls; t != null; t = t.getSuperclass()) {
			for (IVariableBinding f : t.getDeclaredFields()) {
				if (find(f.getAnnotations(), "org.junit.jupiter.api.io.TempDir") == null) continue;
				emitter.fileImports.add(dev.gowt.j2go.Manual.JRT_IMPORT);
				if (Modifier.isStatic(f.getModifiers())) {
					String var = EmitUtil.staticFieldGoName(emitter, emitter.model.lookup(t), f.getName());
					beforeAll.add(0, "func() { " + var + " = jrt.CreateTempDir() }");
					afterAll.add("func() { jrt.RemoveTempDir(" + var + ") }");
				} else {
					String var = recv + "." + emitter.fieldGoName(f);
					beforeEach.add(0, "func(t any) { " + var + " = jrt.CreateTempDir() }");
					afterEach.add("func(t any) { jrt.RemoveTempDir(" + var + ") }");
				}
			}
		}
	}

	// A hook's injected TestInfo is the runner's current test; any other injected parameter is nil.
	private static List<String> nilArgs(IMethodBinding mb) {
		List<String> args = new ArrayList<>();
		for (ITypeBinding p : mb.getParameterTypes()) args.add(isTestInfo(p) ? "junit.Current" : "nil");
		return args;
	}

	private static boolean isTestInfo(ITypeBinding t) {
		return t.getQualifiedName().equals(API + "TestInfo");
	}

	private static void appendList(StringBuilder b, String field, String type, List<String> items) {
		if (items.isEmpty()) return;
		b.append("\t\t").append(field).append(": []").append(type).append("{\n");
		for (String i : items) b.append("\t\t\t").append(i).append(",\n");
		b.append("\t\t},\n");
	}

	/** One entry per test, a @ParameterizedTest expanded per @ValueSource value. */
	private List<String> testEntries(ITypeBinding cls, IMethodBinding mb, Set<String> anns, String recv) {
		String name = mb.getName();
		StringBuilder common = new StringBuilder();
		List<String> tags = new ArrayList<>(tags(cls.getAnnotations()));
		for (ITypeBinding t = cls.getSuperclass(); t != null; t = t.getSuperclass()) tags.addAll(tags(t.getAnnotations()));
		tags.addAll(tags(mb.getAnnotations()));
		if (!tags.isEmpty()) common.append(", Tags: []string{").append(String.join(", ", tags.stream().map(EmitUtil::goStringLiteral).toList())).append("}");
		long timeout = timeoutNanos(mb.getAnnotations());
		if (timeout > 0) common.append(", Timeout: ").append(timeout);
		String skip = skipReason(cls, mb, anns);
		// Runtime conditions keep Run so the test can execute on another platform or environment.
		if (skip != null && !skip.startsWith("junit.")) return List.of("{Name: " + EmitUtil.goStringLiteral(name) + common + ", Skip: " + skip + "}");
		if (skip != null) common.append(", Skip: ").append(skip);
		int params = mb.getParameterTypes().length;
		if (!anns.contains(PARAMS + "ParameterizedTest")) {
			if (params == 1 && isTestInfo(mb.getParameterTypes()[0])) return List.of(entry(name, common, emitter.instanceCall(recv, mb, nilArgs(mb))));
			if (params > 0) return List.of(skipped(name, common, "parameter injection not supported"));
			return List.of(entry(name, common, emitter.instanceCall(recv, mb, List.of())));
		}
		IAnnotationBinding methodSource = find(mb.getAnnotations(), PARAMS + "provider.MethodSource");
		if (methodSource != null && params >= 1) {
			String loop = methodSourceLoop(cls, mb, methodSource, name, common, recv);
			if (loop != null) return List.of(LOOP + loop);
		}
		IAnnotationBinding values = find(mb.getAnnotations(), PARAMS + "provider.ValueSource");
		if (values == null || params != 1) return List.of(skipped(name, common, "parameter source not supported: " + sources(mb)));
		List<String> out = new ArrayList<>();
		Object[] vs = new Object[0];
		for (IMemberValuePairBinding p : values.getAllMemberValuePairs()) {
			if (asArray(p.getValue()).length > 0) vs = asArray(p.getValue());
		}
		for (int i = 0; i < vs.length; i++) {
			String lit = vs[i] instanceof String s ? EmitUtil.goStringLiteral(s) : String.valueOf(vs[i]);
			out.add(entry(name + "[" + (i + 1) + "]", common, emitter.instanceCall(recv, mb, List.of(lit))));
		}
		return out;
	}

	// Marks a registry entry that is a loop over a @MethodSource list rather than a junit.Test literal.
	private static final String LOOP = "\u0000loop:";

	/** A for loop appending one test per element of the static no-argument source method, or null when it is not found. */
	private String methodSourceLoop(ITypeBinding cls, IMethodBinding mb, IAnnotationBinding ann, String name, CharSequence common, String recv) {
		Object[] names = asArray(member(ann, "value"));
		if (names.length != 1) return null;
		for (ITypeBinding t = cls; t != null; t = t.getSuperclass()) {
			for (IMethodBinding src : t.getDeclaredMethods()) {
				if (!src.getName().equals(names[0]) || src.getParameterTypes().length != 0 || !Modifier.isStatic(src.getModifiers())) continue;
				emitter.fileImports.add("fmt");
				emitter.fileImports.add(dev.gowt.j2go.Manual.JRT_IMPORT);
				String source = emitter.staticMethodGoName(src, emitter.model.lookup(t)) + "()";
				ITypeBinding[] pts = mb.getParameterTypes();
				List<String> args = new ArrayList<>();
				// One parameter takes the element itself, several take the elements of its Arguments list.
				String row = pts.length == 1 ? "[]any{v}" : "v.(*jrt.List).ToArray()";
				for (int k = 0; k < pts.length; k++) args.add("jrt.Cast[" + GoTypes.map(pts[k], emitter) + "](row[" + k + "])");
				return "for i, v := range " + source + ".ToArray() {\n\t\trow := " + row + "\n\t\ttests = append(tests, junit.Test{Name: fmt.Sprintf(\""
						+ name + "[%d]\", i+1)" + common + ", Run: func(t any) { " + emitter.instanceCall(recv, mb, args) + " }})\n\t}";
			}
		}
		return null;
	}

	private static String entry(String name, CharSequence common, String call) {
		return "{Name: " + EmitUtil.goStringLiteral(name) + common + ", Run: func(t any) { " + call + " }}";
	}

	private static String skipped(String name, CharSequence common, String reason) {
		return "{Name: " + EmitUtil.goStringLiteral(name) + common + ", Skip: " + EmitUtil.goStringLiteral(reason) + "}";
	}

	private static String sources(IMethodBinding mb) {
		List<String> s = new ArrayList<>();
		for (IAnnotationBinding a : mb.getAnnotations()) {
			if (a.getAnnotationType().getQualifiedName().startsWith(PARAMS + "provider.")) s.add("@" + a.getName());
		}
		return String.join(" ", s);
	}

	/** Go string expression for why the test is skipped, or null to run it. */
	private String skipReason(ITypeBinding cls, IMethodBinding mb, Set<String> anns) {
		for (String a : anns) {
			if (a.startsWith("org.junit.") && !KNOWN.contains(a)) return EmitUtil.goStringLiteral("unsupported annotation @" + a);
		}
		String key = cls.getErasure().getQualifiedName() + "#" + mb.getName();
		// Upstream's own platform conditions do not describe this port: see RUN_DESPITE_UPSTREAM.
		if (RUN_DESPITE_UPSTREAM.contains(key)) return null;
		String notRun = NOT_RUN_UPSTREAM.get(key);
		if (notRun != null) return EmitUtil.goStringLiteral(notRun);
		List<IAnnotationBinding> all = new ArrayList<>(List.of(mb.getAnnotations()));
		for (ITypeBinding t = cls; t != null; t = t.getSuperclass()) all.addAll(List.of(t.getAnnotations()));
		List<String> conditions = new ArrayList<>();
		for (IAnnotationBinding a : all) {
			String reason = condition(a);
			if (reason == null) continue;
			if (!reason.startsWith("junit.")) return reason;
			conditions.add(reason);
		}
		if (conditions.isEmpty()) return null;
		return conditions.size() == 1 ? conditions.getFirst() : "junit.FirstSkip(" + String.join(", ", conditions) + ")";
	}

	private String condition(IAnnotationBinding a) {
		String q = a.getAnnotationType().getQualifiedName();
		String why = (String) member(a, q.equals(API + "Disabled") ? "value" : "disabledReason");
		String reason = EmitUtil.goStringLiteral("@" + a.getName() + (why == null || why.isEmpty() ? "" : ": " + why.strip()));
		switch (q) {
			case API + "Disabled":
				return reason;
			case COND + "DisabledOnOs", COND + "EnabledOnOs": {
				emitter.fileImports.add(JUNIT_IMPORT);
				List<String> systems = new ArrayList<>();
				for (Object os : asArray(member(a, "value"))) {
					String name = ((IVariableBinding) os).getName();
					systems.add(EmitUtil.goStringLiteral(name.equals("MAC") ? "darwin" : name.toLowerCase(Locale.ROOT)));
				}
				return "junit.SkipOnOS(" + q.equals(COND + "EnabledOnOs") + ", " + reason
						+ (systems.isEmpty() ? "" : ", " + String.join(", ", systems)) + ")";
			}
			case COND + "DisabledIfEnvironmentVariable":
				emitter.fileImports.add(JUNIT_IMPORT);
				return "junit.SkipIfEnv(" + EmitUtil.goStringLiteral((String) member(a, "named")) + ", "
						+ EmitUtil.goStringLiteral((String) member(a, "matches")) + ", " + reason + ")";
			default:
				// DisabledIfSystemProperty: Go has no Java system properties, the property is never set.
				return null;
		}
	}

	private static long timeoutNanos(IAnnotationBinding[] anns) {
		IAnnotationBinding t = find(anns, API + "Timeout");
		if (t == null) return 0;
		long v = ((Number) member(t, "value")).longValue();
		Object unit = member(t, "unit");
		String u = unit instanceof IVariableBinding vb ? vb.getName() : "SECONDS";
		return java.util.concurrent.TimeUnit.valueOf(u).toNanos(v);
	}

	/** Every method the class's tests see: each signature's most-derived declaration, superclass first. */
	private static List<IMethodBinding> effectiveMethods(ITypeBinding cls) {
		List<ITypeBinding> chain = new ArrayList<>();
		for (ITypeBinding t = cls; t != null && !t.getQualifiedName().equals("java.lang.Object"); t = t.getSuperclass()) chain.add(0, t);
		List<IMethodBinding> out = new ArrayList<>();
		for (int i = 0; i < chain.size(); i++) {
			for (IMethodBinding m : chain.get(i).getDeclaredMethods()) {
				if (m.isConstructor() || overriddenBelow(m, chain.subList(i + 1, chain.size()))) continue;
				out.add(m);
			}
		}
		return out;
	}

	private static boolean overriddenBelow(IMethodBinding m, List<ITypeBinding> subclasses) {
		for (ITypeBinding t : subclasses) {
			for (IMethodBinding s : t.getDeclaredMethods()) {
				if (s.overrides(m)) return true;
			}
		}
		return false;
	}

	/** @TestMethodOrder(OrderAnnotation / MethodName) on the class; declaration order otherwise. */
	private static List<IMethodBinding> orderTests(ITypeBinding cls, List<IMethodBinding> methods) {
		IAnnotationBinding order = null;
		for (ITypeBinding t = cls; t != null && order == null; t = t.getSuperclass()) order = find(t.getAnnotations(), API + "TestMethodOrder");
		if (order == null) return methods;
		String orderer = ((ITypeBinding) member(order, "value")).getName();
		List<IMethodBinding> sorted = new ArrayList<>(methods);
		if (orderer.equals("MethodName")) {
			sorted.sort(Comparator.comparing(IMethodBinding::getName));
		} else if (orderer.equals("OrderAnnotation")) {
			sorted.sort(Comparator.comparingInt(m -> {
				IAnnotationBinding o = find(m.getAnnotations(), API + "Order");
				return o == null ? Integer.MAX_VALUE / 2 : ((Number) member(o, "value")).intValue();
			}));
		}
		return sorted;
	}

	private String constructor(ITypeBinding cls, TypeModel.ClassInfo ci) {
		String prefix = (Modifier.isPublic(cls.getModifiers()) ? "New" : "new") + ci.goFuncPrefix;
		for (IMethodBinding m : cls.getDeclaredMethods()) {
			if (m.isConstructor() && m.getParameterTypes().length == 0 && !m.isDefaultConstructor()) {
				return emitter.ctorGoName(m, (Modifier.isPublic(m.getModifiers()) ? "New" : "new") + ci.goFuncPrefix);
			}
		}
		return prefix;
	}

	private static List<String> tags(IAnnotationBinding[] anns) {
		List<String> out = new ArrayList<>();
		for (IAnnotationBinding a : anns) {
			String q = a.getAnnotationType().getQualifiedName();
			if (q.equals(API + "Tag")) out.add((String) member(a, "value"));
			if (q.equals(API + "Tags")) {
				for (Object t : asArray(member(a, "value"))) out.add((String) member((IAnnotationBinding) t, "value"));
			}
		}
		return out;
	}

	private static Set<String> annotationNames(IAnnotationBinding[] anns) {
		Set<String> s = new LinkedHashSet<>();
		for (IAnnotationBinding a : anns) s.add(a.getAnnotationType().getQualifiedName());
		return s;
	}

	private static IAnnotationBinding find(IAnnotationBinding[] anns, String qualified) {
		for (IAnnotationBinding a : anns) {
			if (a.getAnnotationType().getQualifiedName().equals(qualified)) return a;
		}
		return null;
	}

	private static Object member(IAnnotationBinding a, String name) {
		for (IMemberValuePairBinding p : a.getAllMemberValuePairs()) {
			if (p.getName().equals(name)) return p.getValue();
		}
		return null;
	}

	private static Object[] asArray(Object v) {
		return v instanceof Object[] arr ? arr : v == null ? new Object[0] : new Object[]{v};
	}
}
