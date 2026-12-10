package fixture;

public class FromIndex {
	int lastChar(char c, int from) { return "a-b-c".lastIndexOf(c, from); }
	int lastString(String needle, int from) { return "abcabc".lastIndexOf(needle, from); }
	int lastPlain(String needle) { return "abcabc".lastIndexOf(needle); }
	int firstString(String needle, int from) { return "abcabc".indexOf(needle, from); }
}
