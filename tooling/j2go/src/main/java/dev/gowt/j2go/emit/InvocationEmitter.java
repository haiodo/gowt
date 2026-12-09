package dev.gowt.j2go.emit;

import dev.gowt.j2go.GoTypes;
import dev.gowt.j2go.Manual;
import dev.gowt.j2go.Names;
import dev.gowt.j2go.TypeModel;
import org.eclipse.jdt.core.dom.*;

import java.util.ArrayList;
import java.util.List;

/** Method invocation, new, argument building/adaptation. */
final class InvocationEmitter {

	private final Emitter emitter;

	InvocationEmitter(Emitter emitter) {
		this.emitter = emitter;
	}

	// ---------------------------------------------------------------- calls / new

	String emitMethodInvocation(MethodInvocation mi) {
		String call = emitMethodInvocation0(mi);
		IMethodBinding declared = mi.resolveMethodBinding();
		if (emitter.model.nullableStrings.needsNormalizing(mi)) {
			emitter.fileImports.add(Manual.JRT_IMPORT);
			return "jrt.NullToEmpty(" + call + ")";
		}
		if (declared == null || call.startsWith("jrt.Cast[")) return call;
		return ErasedGenerics.castCall(emitter, call, declared, mi.getExpression() != null ? mi.getExpression().resolveTypeBinding()
				: emitter.currentClassInfo == null ? null : emitter.currentClassInfo.binding);
	}

	private String emitMethodInvocation0(MethodInvocation mi) {
		IMethodBinding mb = mi.resolveMethodBinding();
		ITypeBinding declaring = mb.getDeclaringClass();
		String qualified = declaring.getErasure().getQualifiedName();

		String intrinsic = emitter.tryIntrinsic(mi, mb);
		if (intrinsic != null) return intrinsic;

		List<String> args = buildArgs(mi.arguments(), mb);

		// list.toArray(new T[0]): jrt.List.ToArray is []any, a typed slice needs the element type.
		if (qualified.startsWith("java.util.") && mb.getName().equals("toArray") && (args.size() == 1 || qualified.equals("java.util.stream.IntStream")) && mi.getExpression() != null
				&& mb.getReturnType().isArray() && dev.gowt.j2go.GoTypes.map(mi.getExpression().resolveTypeBinding(), emitter).equals("*jrt.List")) {
			emitter.fileImports.add(dev.gowt.j2go.Manual.JRT_IMPORT);
			return "jrt.ToSlice[" + dev.gowt.j2go.GoTypes.map(mb.getReturnType().getComponentType(), emitter) + "](" + emitter.expr(mi.getExpression()) + ")";
		}

		// Per-signature override first: the generic per-type Manual dispatch below has no
		// overload awareness, so an overloaded manual method (e.g. Display.map) needs this.
		String manualMethodGoName = Manual.manualMethod(Names.erasureKey(mb));
		// PI structs cannot name swt types: GdkRectangle.toRectangle() is inlined at the call site.
		if (manualMethodGoName != null && manualMethodGoName.equals(Manual.GDK_RECTANGLE_TO_RECTANGLE)) {
			String r = emitter.expr(mi.getExpression());
			return "NewRectangle(" + r + ".X, " + r + ".Y, " + r + ".Width, " + r + ".Height)";
		}
		if (manualMethodGoName != null) {
			if (Modifier.isStatic(mb.getModifiers())) {
				TypeModel.ClassInfo declCi = emitter.model.lookup(declaring);
				if (manualMethodGoName.startsWith("jrt.")) emitter.fileImports.add(Manual.JRT_IMPORT);
				String fn = declCi != null ? emitter.qualify(manualMethodGoName, declCi) : emitter.qualifyManual(manualMethodGoName, declaring);
				addressStructArgs(mi, mb, args);
				return fn + "(" + String.join(", ", args) + ")";
			}
			String manualRecv = mi.getExpression() != null ? emitter.expr(mi.getExpression()) : "this";
			return castErased(manualRecv + "." + manualMethodGoName + "(" + String.join(", ", args) + ")", mb);
		}

		// A manual value type backed by a bare "any" (java.util.Map, ...) has no real Go method to
		// dispatch to - fall through to the ordinary "unresolved call" degrade below instead.
		if (Manual.isManual(qualified) && !Manual.isBareAny(qualified)) {
			// A char literal is an untyped rune constant: typed, so an `any` parameter (StringBuilder.append) sees a char.
			for (int i = 0; i < args.size() && i < mb.getParameterTypes().length; i++) {
				if (mb.getParameterTypes()[i].getName().equals("char")) args.set(i, "uint16(" + args.get(i) + ")");
			}
			if (Modifier.isStatic(mb.getModifiers())) {
				emitter.addManualImport(qualified);
				return emitter.qualifyManual(Manual.staticMethod(qualified, mb), declaring) + "(" + String.join(", ", args) + ")";
			}
			String recv = mi.getExpression() != null ? emitter.expr(mi.getExpression()) : "this";
			return castErased(recv + "." + Manual.instanceMember(mb.getName()) + "(" + String.join(", ", args) + ")", mb);
		}

		// Receiver is manual but inherits a real translated method (Caret/IME extend Widget) - no
		// .impl to dispatch through, and Manual.instanceMember's bare capitalize picks the wrong
		// overload (sendEvent(int) -> SendEventEventType); name it as that class would instead.
		if (mi.getExpression() != null && !Modifier.isStatic(mb.getModifiers())) {
			ITypeBinding receiverType = mi.getExpression().resolveTypeBinding();
			String receiverQualified = receiverType == null ? null : receiverType.getErasure().getQualifiedName();
			if (receiverQualified != null && Manual.isManual(receiverQualified) && !Manual.isBareAny(receiverQualified)
					&& emitter.model.lookup(receiverType) == null) {
				String recv = emitter.expr(mi.getExpression());
				TypeModel.ClassInfo declCi = emitter.model.lookup(declaring);
				String goName;
				if (declCi != null && !declCi.splitsDispatch()) {
					String sig = TypeModel.signature(mb);
					TypeModel.ClassInfo point = declCi.overridePoint(sig);
					goName = point != null ? declCi.root.overriddenRootMethodGoNames.get(sig)
							: emitter.names.goMemberName(mb, Names.javaMethodBaseGoName(mb.getName()));
				} else if (declCi != null) {
					// A hand-written stub mirrors the public (natural) name, never a dispatch name.
					goName = emitter.names.goMemberName(mb, Names.javaMethodBaseGoName(mb.getName()));
				} else {
					goName = Manual.instanceMember(mb.getName());
				}
				return recv + "." + goName + "(" + String.join(", ", args) + ")";
			}
		}

		// A method the anonymous class declares itself, a helper or an override (TableAccessibleDelegate's getColumns), is a func
		// field of the generated struct (FunctionalEmitter).
		if (emitter.anonType != null && !Modifier.isStatic(mb.getModifiers()) && declaring.getErasure().isEqualTo(emitter.anonType.getErasure())) {
			String recv = mi.getExpression() != null ? emitter.expr(mi.getExpression()) : emitter.anonThis;
			return recv + "." + emitter.anonMethodField(mb, emitter.anonType) + "(" + String.join(", ", args) + ")";
		}

		TypeModel.ClassInfo ci = emitter.model.lookup(declaring);
		if (ci == null) {
			boolean enumColl = qualified.equals("java.util.EnumSet") || qualified.equals("java.util.EnumMap");
			String hint = enumColl ? " (EnumSet and EnumMap are not in jrt yet, task 25)" : "";
			emitter.unsupported.add("MethodInvocation: unresolved declaring type " + qualified + "." + mb.getName() + hint);
			// Receiver/args are referenced inside the panic closure (a local used only here must not
			// go "declared and not used"), not hoisted before it: evaluating them eagerly would break
			// && / || short-circuiting around a call that is never reached. A static call's
			// receiver is a type qualifier (Integer.toHexString), not a value.
			List<String> uses = new ArrayList<>(args);
			if (mi.getExpression() != null && !Modifier.isStatic(mb.getModifiers())) uses.add(0, emitter.expr(mi.getExpression()));
			return usingArgs(emitter.panicClosure(mi, "unresolved call " + mb.getName() + hint), uses);
		}

		// ClassEmitter skips generic methods (Display.syncCall) unless the round emits them erased.
		if (mb.getMethodDeclaration().getTypeParameters().length > 0 && !Modifier.isStatic(mb.getModifiers())
				&& !emitter.emitsErasedGenerics(declaring)) {
			emitter.unsupported.add("MethodInvocation: generic method " + qualified + "." + mb.getName() + " not translated");
			List<String> uses = new ArrayList<>(args);
			if (mi.getExpression() != null && !Modifier.isStatic(mb.getModifiers())) uses.add(0, emitter.expr(mi.getExpression()));
			return usingArgs(emitter.panicClosure(mi, "unresolved call " + mb.getName()), uses);
		}

		// A receiver of a degraded (untranslated) SWT type is `any`: the call cannot be made.
		if (emitter.degradesUnresolvedTypes() && mi.getExpression() != null && !Modifier.isStatic(mb.getModifiers())
				&& mi.getExpression().resolveTypeBinding() != null
				&& dev.gowt.j2go.GoTypes.map(mi.getExpression().resolveTypeBinding(), emitter).equals("any")) {
			emitter.unsupported.add("MethodInvocation: receiver of untranslated type " + mi.getExpression().resolveTypeBinding().getQualifiedName() + "." + mb.getName());
			List<String> uses = new ArrayList<>(args);
			uses.add(0, emitter.expr(mi.getExpression()));
			return usingArgs(emitter.panicClosure(mi, "unresolved call " + mb.getName()), uses);
		}

		if (Modifier.isStatic(mb.getModifiers())) {
			String goName = emitter.staticMethodGoName(mb, ci);
			// A struct JNI passes by pointer (memmove's dest, objc_msgSend_stret's result, see
			// NativeEmitter.paramType): Java mutates the caller's object, Go needs its address.
			addressStructArgs(mi, mb, args);
			return goName + "(" + String.join(", ", args) + ")";
		}

		addressStructArgs(mi, mb, args);
		String recv = mi.getExpression() != null ? emitter.expr(mi.getExpression()) : emitter.implicitThis(declaring);
		String base = Names.javaMethodBaseGoName(mb.getName());
		String sig = TypeModel.signature(mb);
		TypeModel.ClassInfo point = ci.overridePoint(sig);
		// Another package can't reach an unexported dispatch name: it calls the point's exported
		// wrapper, which dispatches through impl itself.
		boolean viaWrapper = point != null && ci.splitsDispatch() && !ci.root.goPackage.equals(emitter.currentGoPackage);
		boolean overridden = point != null && !viaWrapper;
		String goName = overridden ? ci.root.overriddenRootMethodGoNames.get(sig)
				: emitter.names.goMemberName(viaWrapper ? point.declaredBinding(sig) : mb, base);
		String callText = overridden
				? recv + emitter.implAccess(ci.root) + "." + goName + "(" + String.join(", ", args) + ")"
				: recv + "." + goName + "(" + String.join(", ", args) + ")";

		if (point != null) {
			ITypeBinding staticReturnType = mb.getReturnType(); // as resolved at THIS call site (covariant-aware)
			TypeModel.ClassInfo rootCi = ci.root;
			ITypeBinding declared = ci.overridePoint(sig).declaredBinding(sig).getReturnType();
			if (staticReturnType != null && !staticReturnType.getErasure().isEqualTo(declared.getErasure())) {
				TypeModel.ClassInfo target = emitter.model.lookup(staticReturnType);
				if (target != null && !target.isStruct) {
					String tmp = "t" + (++emitter.tempCounter);
					emitter.prelude.add(tmp + " := " + callText);
					String helper = emitter.ensureCascadeHelper(rootCi, target);
					String tmp2 = "t" + (++emitter.tempCounter);
					// tmp's own Go type is target (the covariant return type), not rootCi's package - except
					// when the call was emitted at its declared type variable, erased to `any`: then there is
					// no impl to climb and the helper takes the value as it is.
					boolean erasedToAny = GoTypes.map(declared, emitter).equals("any");
					emitter.prelude.add(tmp2 + ", _ := " + helper + "(" + tmp + (erasedToAny ? "" : emitter.implAccess(target.root)) + ")");
					return tmp2;
				}
			}
		}
		return callText;
	}

	private void addressStructArgs(MethodInvocation mi, IMethodBinding mb, List<String> args) {
		for (int i = 0; i < args.size(); i++) {
			boolean byAddress = Modifier.isNative(mb.getModifiers()) ? Modifier.isStatic(mb.getModifiers()) && emitter.model.isNativeStructPointerParam(mb, i) : emitter.model.mutatedParams.isMutated(mb, i);
			if (byAddress) args.set(i, addressOf((Expression) mi.arguments().get(i), args.get(i)));
		}
	}

	private String addressOf(Expression e, String text) {
		if (e instanceof NullLiteral) return "nil";
		if (e instanceof Name n && n.resolveBinding() instanceof IVariableBinding v && emitter.model.mutatedParams.isMutatedParam(v)) return text; // already a pointer
		if (e instanceof Name || e instanceof FieldAccess || e instanceof ArrayAccess || e instanceof ClassInstanceCreation) {
			return "&" + text;
		}
		String tmp = "t" + (++emitter.tempCounter);
		emitter.prelude.add(tmp + " := " + text);
		return "&" + tmp;
	}

	/** A manual container's generic method (Map.get, Queue.poll) returns any in Go; the call site
	 * expects the type argument's Go type. */
	private String castErased(String call, IMethodBinding mb) {
		if (!mb.getMethodDeclaration().getReturnType().isTypeVariable()) return call;
		String goType = dev.gowt.j2go.GoTypes.map(mb.getReturnType(), emitter);
		if (goType.equals("any")) return call;
		emitter.fileImports.add(dev.gowt.j2go.Manual.JRT_IMPORT);
		return "jrt.Cast[" + goType + "](" + call + ")";
	}

	List<String> buildArgs(List<?> javaArgs, IMethodBinding mb) {
		List<String> args = new ArrayList<>();
		ITypeBinding[] paramTypes = mb.getParameterTypes();
		// Varargs param type is already an array (paramList gets []int32 for free); only the call
		// site needs fixing, collecting trailing args into a slice literal.
		int fixedCount = mb.isVarargs() ? paramTypes.length - 1 : paramTypes.length;
		for (int i = 0; i < fixedCount && i < javaArgs.size(); i++) {
			Expression a = (Expression) javaArgs.get(i);
			String text = emitter.adaptNumeric(emitter.expr(a), a.resolveTypeBinding(), paramTypes[i]);
			args.add(ErasedGenerics.erasedFunc(emitter, text, a, mb, i));
		}
		if (!mb.isVarargs()) {
			for (int i = fixedCount; i < javaArgs.size(); i++) {
				args.add(emitter.expr((Expression) javaArgs.get(i)));
			}
			return args;
		}
		ITypeBinding varargArrayType = paramTypes[paramTypes.length - 1];
		boolean passedAsArray = javaArgs.size() == paramTypes.length && isArrayTyped((Expression) javaArgs.get(javaArgs.size() - 1));
		if (passedAsArray) {
			args.add(emitter.expr((Expression) javaArgs.get(javaArgs.size() - 1)));
			return args;
		}
		ITypeBinding componentType = varargArrayType.getComponentType();
		List<String> elems = new ArrayList<>();
		for (int i = fixedCount; i < javaArgs.size(); i++) {
			Expression a = (Expression) javaArgs.get(i);
			elems.add(emitter.adaptNumeric(emitter.expr(a), a.resolveTypeBinding(), componentType));
		}
		args.add(dev.gowt.j2go.GoTypes.map(varargArrayType, emitter) + "{" + String.join(", ", elems) + "}");
		return args;
	}

	private boolean isArrayTyped(Expression e) {
		ITypeBinding t = e.resolveTypeBinding();
		return t != null && t.isArray();
	}

	String adaptArg(Expression a, IMethodBinding mb, int i) {
		ITypeBinding[] paramTypes = mb.getParameterTypes();
		String text = emitter.expr(a);
		if (i < paramTypes.length) text = emitter.adaptNumeric(text, a.resolveTypeBinding(), paramTypes[i]);
		return text;
	}

	// Java exception classes are Go error values (GoTypes) backed by internal/jrt's structs.
	private String newJavaException(String qualified, ClassInstanceCreation cic) {
		// The concrete type is not modeled: catch dispatch only sees Go error.
		String goType = switch (qualified) {
			case Manual.JAVA_RUNTIME_EXCEPTION, Manual.JAVA_EXCEPTION, "java.lang.IllegalStateException",
					"java.lang.UnsupportedOperationException" -> "jrt.RuntimeException";
			case Manual.JAVA_ERROR, Manual.JAVA_THROWABLE, "java.lang.AssertionError" -> "jrt.JavaError";
			default -> null;
		};
		if (goType == null) return null;
		emitter.fileImports.add(dev.gowt.j2go.Manual.JRT_IMPORT);
		List<?> args = cic.arguments();
		String msg = args.isEmpty() ? "" : "Message: " + emitter.expr((Expression) args.get(0));
		return "&" + goType + "{" + msg + "}";
	}

	/** new Callback(target, "method", argCount) -> a Go closure calling that method directly
	 * (README "Callback design"). */
	private String emitCallback(ClassInstanceCreation cic) {
		List<?> a = cic.arguments();
		Expression recv = (Expression) a.get(0);
		if (a.size() == 4) return emitTypedCallback(cic, recv);
		if (a.size() == 5) return emitIndexedCallback(cic, recv);
		if (a.size() != 3 || !(a.get(1) instanceof StringLiteral name) || !(a.get(2) instanceof NumberLiteral argc)) {
			emitter.unsupported.add("ClassInstanceCreation: Callback shape " + cic);
			return emitter.panicClosure(cic, "unsupported Callback");
		}
		int n = Integer.parseInt(argc.getToken());
		// `Class<?> clazz = getClass(); new Callback(clazz, ...)`: the local is otherwise unused.
		if (recv instanceof SimpleName) emitter.prelude.add("_ = " + emitter.expr(recv));
		ITypeBinding cls = recv instanceof TypeLiteral tl ? tl.getType().resolveBinding() : emitter.currentClassInfo.binding;
		if (recv instanceof SimpleName) {
			String inlined = emitter.localClassCallback(recv.resolveTypeBinding(), name.getLiteralValue(), n, cic);
			if (inlined != null) return inlined;
		}
		IMethodBinding target = findCallbackTarget(cls, name.getLiteralValue(), n);
		if (target == null) {
			emitter.unsupported.add("ClassInstanceCreation: Callback target not found " + cic);
			return emitter.panicClosure(cic, "unsupported Callback");
		}
		List<String> args = new ArrayList<>();
		for (int i = 0; i < n; i++) args.add("args[" + i + "]");
		String call;
		TypeModel.ClassInfo ci = emitter.model.lookup(target.getDeclaringClass());
		if (Modifier.isStatic(target.getModifiers())) {
			call = emitter.staticMethodGoName(target, ci) + "(" + String.join(", ", args) + ")";
		} else {
			call = callText(recv instanceof ThisExpression ? emitter.expr(recv) : "this", target, ci, args);
		}
		String body = target.getReturnType().getName().equals("void") ? call + "; return 0" : "return " + call;
		return "NewCallbackFn(func(args []int64) int64 { " + body + " }, " + n + ")";
	}

	/** new Callback(getClass(), "callback" + i, argCount, true, errorResult) (COMObject): one array-based static target per
	 * index, chosen at run time. The closure takes the whole argument list, as the target's long[] parameter does. */
	private String emitIndexedCallback(ClassInstanceCreation cic, Expression recv) {
		List<?> a = cic.arguments();
		if (!(a.get(1) instanceof InfixExpression name) || !(name.getLeftOperand() instanceof StringLiteral prefix)
				|| !(a.get(3) instanceof BooleanLiteral bl) || !bl.booleanValue()) {
			emitter.unsupported.add("ClassInstanceCreation: Callback shape " + cic);
			return emitter.panicClosure(cic, "unsupported Callback");
		}
		ITypeBinding cls = recv instanceof TypeLiteral tl ? tl.getType().resolveBinding() : emitter.currentClassInfo.binding;
		StringBuilder cases = new StringBuilder();
		for (IMethodBinding m : cls.getDeclaredMethods()) {
			String n = m.getName();
			if (!n.startsWith(prefix.getLiteralValue()) || !Modifier.isStatic(m.getModifiers()) || m.getParameterTypes().length != 1) continue;
			String idx = n.substring(prefix.getLiteralValue().length());
			if (!idx.matches("\\d+")) continue;
			TypeModel.ClassInfo ci = emitter.model.lookup(m.getDeclaringClass());
			cases.append("case ").append(idx).append(": return NewCallbackFn(func(args []int64) int64 { return ")
					.append(emitter.staticMethodGoName(m, ci)).append("(args) }, argc)\n");
		}
		return "func() *Callback { idx, argc := " + emitter.expr(name.getRightOperand()) + ", " + emitter.expr((Expression) a.get(2))
				+ "\nswitch idx {\n" + cases + "}\npanic(\"no callback\")\n}()";
	}

	/** new Callback(target, "method", ret.class, new Type[]{long.class, double.class, ...}): a closure with those Go
	 * param types, so floating-point arguments arrive in their own registers. */
	private String emitTypedCallback(ClassInstanceCreation cic, Expression recv) {
		List<?> a = cic.arguments();
		if (!(a.get(1) instanceof StringLiteral name) || !(a.get(2) instanceof TypeLiteral ret) || !(a.get(3) instanceof ArrayCreation ac) || ac.getInitializer() == null) {
			emitter.unsupported.add("ClassInstanceCreation: Callback shape " + cic);
			return emitter.panicClosure(cic, "unsupported Callback");
		}
		List<String> params = new ArrayList<>(), args = new ArrayList<>();
		for (Object o : ac.getInitializer().expressions()) {
			String t = GoTypes.map(((TypeLiteral) o).getType().resolveBinding(), emitter);
			params.add("a" + params.size() + " " + t);
			args.add("a" + args.size());
		}
		ITypeBinding cls = recv instanceof TypeLiteral tl ? tl.getType().resolveBinding() : emitter.currentClassInfo.binding;
		IMethodBinding target = findCallbackTarget(cls, name.getLiteralValue(), args.size());
		if (target == null) {
			emitter.unsupported.add("ClassInstanceCreation: Callback target not found " + cic);
			return emitter.panicClosure(cic, "unsupported Callback");
		}
		String retGo = GoTypes.map(ret.getType().resolveBinding(), emitter);
		TypeModel.ClassInfo tci = emitter.model.lookup(target.getDeclaringClass());
		String call = Modifier.isStatic(target.getModifiers()) ? emitter.staticMethodGoName(target, tci) + "(" + String.join(", ", args) + ")"
				: callText(isClassValue(recv) ? "this" : emitter.expr(recv), target, tci, args);
		return "NewCallbackTyped(func(" + String.join(", ", params) + ") " + retGo + " { " + (retGo.isEmpty() ? "" : "return ") + call + " })";
	}

	// `getClass()`, `X.class` or a Class variable name the receiver's class, not an object.
	private static boolean isClassValue(Expression recv) {
		ITypeBinding t = recv.resolveTypeBinding();
		return t != null && t.getErasure().getQualifiedName().equals("java.lang.Class");
	}

	private IMethodBinding findCallbackTarget(ITypeBinding cls, String name, int argc) {
		for (ITypeBinding t = cls; t != null; t = t.getSuperclass()) {
			for (IMethodBinding m : t.getDeclaredMethods()) {
				if (m.getName().equals(name) && m.getParameterTypes().length == argc) return m;
			}
		}
		return null;
	}

	/** recv.goName(args), through the impl cascade when mb is an override point. */
	String callText(String recv, IMethodBinding mb, TypeModel.ClassInfo ci, List<String> args) {
		String sig = TypeModel.signature(mb);
		boolean overridden = ci.overridePoint(sig) != null;
		String goName = overridden ? ci.root.overriddenRootMethodGoNames.get(sig)
				: emitter.names.goMemberName(mb, Names.javaMethodBaseGoName(mb.getName()));
		return recv + (overridden ? emitter.implAccess(ci.root) : "") + "." + goName + "(" + String.join(", ", args) + ")";
	}

	// References the args inside the panic closure: a local used only there must not go unused.
	private static String usingArgs(String closure, List<String> uses) {
		if (uses.isEmpty()) return closure;
		int brace = closure.indexOf("{ ") + 2;
		return closure.substring(0, brace) + "_ = []any{" + String.join(", ", uses) + "}; " + closure.substring(brace);
	}

	String emitNew(ClassInstanceCreation cic) {
		IMethodBinding ctor = cic.resolveConstructorBinding();
		ITypeBinding declaring = ctor.getDeclaringClass();
		TypeModel.ClassInfo ci = emitter.model.lookup(declaring);
		if (cic.getAnonymousClassDeclaration() != null) return emitter.emitAnonymous(cic);
		if (ci == null) {
			String qualified = declaring.getErasure().getQualifiedName();
			if (qualified.equals("org.eclipse.swt.internal.Callback")) return emitCallback(cic);
			// A bare lock object (`trackingLock = new Object()`): only its identity matters.
			if (qualified.equals("java.lang.Object")) return "any(&struct{}{})";
			// A method-only local class has no Go type: its one use is a Callback target (FunctionalEmitter.localClassCallback).
			if (declaring.isLocal() && !declaring.isAnonymous() && cic.arguments().isEmpty()
					&& ((CompilationUnit) cic.getRoot()).findDeclaringNode(declaring) instanceof TypeDeclaration td
					&& FunctionalEmitter.isMethodOnlyLocalClass(td)) return "any(&struct{}{})";
			String exception = newJavaException(qualified, cic);
			if (exception != null) return exception;
			// new String(char[]): the only java.lang.String constructor used in the translated
			// set (NSString.getString()) - buffer holds UTF-16 code units, same as Java's char[].
			// new String(char[], offset, count) (TextLayout) slices the same buffer.
			int n = ctor.getParameterTypes().length;
			if (qualified.equals("java.lang.String") && (n == 1 || n == 3)
					&& ctor.getParameterTypes()[0].isArray()
					&& ctor.getParameterTypes()[0].getComponentType().getName().equals("char")) {
				emitter.fileImports.add(Manual.JRT_IMPORT);
				String arg = emitter.expr((Expression) cic.arguments().get(0));
				if (n == 3) {
					String off = emitter.expr((Expression) cic.arguments().get(1));
					arg += "[" + off + ":" + off + "+" + emitter.expr((Expression) cic.arguments().get(2)) + "]";
				}
				return "jrt.FromChars(" + arg + ")";
			}
			// Thread is a bare any (Manual) except for the one shape the tests use: a runnable run by start()/join().
			if (qualified.equals("java.lang.Thread") && (n == 1 || n == 2) && ctor.getParameterTypes()[0].getQualifiedName().equals("java.lang.Runnable")) {
				emitter.fileImports.add(dev.gowt.j2go.Manual.JRT_IMPORT);
				return "jrt.NewThread(" + buildArgs(cic.arguments(), ctor).get(0) + ")";
			}
			// new PrintStream(out, ...): value-typed in Manual, so no constructor call would come out of it.
			if (qualified.equals("java.io.PrintStream")) {
				emitter.fileImports.add(dev.gowt.j2go.Manual.JRT_IMPORT);
				return "jrt.NewPrintStream(" + String.join(", ", buildArgs(cic.arguments(), ctor)) + ")";
			}
			// BufferedInputStream only adds buffering: the wrapped stream is the value.
			if (qualified.equals("java.io.BufferedInputStream") && n == 1) return emitter.expr((Expression) cic.arguments().get(0));
			// new String(byte[]) and new String(byte[], Charset): the bytes are UTF-8.
			if (qualified.equals("java.lang.String") && (n == 1 || n == 2) && ctor.getParameterTypes()[0].isArray()
					&& ctor.getParameterTypes()[0].getComponentType().getName().equals("byte")) {
				emitter.fileImports.add(dev.gowt.j2go.Manual.JRT_IMPORT);
				return "jrt.StringFromBytes(" + emitter.expr((Expression) cic.arguments().get(0)) + ")";
			}
			// new String(String) is a copy; Go strings are values.
			if (qualified.equals("java.lang.String") && n == 1 && ctor.getParameterTypes()[0].getQualifiedName().equals("java.lang.String")) {
				return emitter.expr((Expression) cic.arguments().get(0));
			}
			if (Manual.isManual(qualified)) {
				// A value-type manual entry (any/error/...) has no real constructor function -
				// "new X()" is just its zero value, same as an ordinary unresolved type would get.
				if (Manual.isValueType(qualified)) {
					// The arguments are still evaluated, as in Java (and so count as used in Go).
					List<String> valueArgs = buildArgs(cic.arguments(), ctor);
					if (valueArgs.isEmpty()) return emitter.zeroValue(declaring);
					return "func() " + dev.gowt.j2go.GoTypes.map(declaring, emitter) + " { _ = []any{" + String.join(", ", valueArgs)
							+ "}; return " + emitter.zeroValue(declaring) + " }()";
				}
				emitter.addManualImport(qualified);
				List<String> manualArgs = buildArgs(cic.arguments(), ctor);
				return emitter.qualifyManual(Manual.ctorFuncName(qualified), declaring) + "(" + String.join(", ", manualArgs) + ")";
			}
			emitter.unsupported.add("ClassInstanceCreation: unresolved type " + declaring.getQualifiedName());
			return usingArgs(emitter.panicClosure(cic, "unresolved new " + declaring.getName()), buildArgs(cic.arguments(), ctor));
		}
		// struct classes (NSPoint, NSRect, ...) have no declared constructor in the Java source
		// (JLS implicit no-arg ctor only): "new X()" is a zero-value composite literal.
		if (ci.isStruct) return emitter.qualifiedTypeName(ci) + "{}";
		boolean pub = TypeModel.exportsConstructor(ctor, ci);
		String prefix = emitter.qualify((pub ? "New" : "new") + ci.goFuncPrefix, ci);
		String goName = emitter.ctorGoName(ctor, prefix);
		List<String> args = buildArgs(cic.arguments(), ctor);
		if (!EmitUtil.isInnerClass(declaring)) return goName + "(" + String.join(", ", args) + ")";
		if (ConstructorEmitter.outerFirst(ci)) {
			ITypeBinding outerType = declaring.getDeclaringClass();
			String outerInst = cic.getExpression() != null ? emitter.upcastObject(emitter.expr(cic.getExpression()), cic.getExpression().resolveTypeBinding(), outerType)
					: OuterThis.path(emitter, outerType);
			return goName + "(" + outerInst + (args.isEmpty() ? "" : ", " + String.join(", ", args)) + ")";
		}
		// Set after construction: fine as long as the inner ctor itself doesn't reach the outer.
		String tmp = "inner" + (++emitter.tempCounter);
		emitter.prelude.add(tmp + " := " + goName + "(" + String.join(", ", args) + ")");
		// The outer instance: the explicit one (outer.new Inner()), else the enclosing instance of the outer type.
		ITypeBinding outer = declaring.getDeclaringClass();
		String outerInstance = cic.getExpression() != null ? emitter.upcastObject(emitter.expr(cic.getExpression()), cic.getExpression().resolveTypeBinding(), outer)
				: OuterThis.path(emitter, outer);
		emitter.prelude.add(tmp + "." + EmitUtil.OUTER_FIELD + " = " + outerInstance);
		return tmp;
	}
}
